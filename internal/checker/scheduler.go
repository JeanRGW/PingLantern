package checker

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/JeanRGW/PingLantern/internal/metrics"
	"github.com/JeanRGW/PingLantern/internal/notifier"
	"github.com/JeanRGW/PingLantern/internal/store"
)

// Scheduler continuously runs due probes with bounded concurrency and manages incidents/alerts.
type Scheduler struct {
	store          *store.Store
	prober         *Prober
	dispatcher     *notifier.Dispatcher
	metrics        *metrics.Metrics
	logger         *slog.Logger
	maxConcurrency int
	retentionDays  int
	sslAlertDays   []int

	mu          sync.Mutex
	inFlight    map[string]struct{}
	lastTickSec atomic.Int64
}

// NewScheduler constructs a Scheduler.
func NewScheduler(
	st *store.Store,
	prober *Prober,
	dispatcher *notifier.Dispatcher,
	m *metrics.Metrics,
	logger *slog.Logger,
	maxConcurrency int,
	retentionDays int,
	sslAlertDays []int,
) *Scheduler {
	if maxConcurrency < 1 {
		maxConcurrency = 10
	}
	return &Scheduler{
		store:          st,
		prober:         prober,
		dispatcher:     dispatcher,
		metrics:        m,
		logger:         logger,
		maxConcurrency: maxConcurrency,
		retentionDays:  retentionDays,
		sslAlertDays:   sslAlertDays,
		inFlight:       make(map[string]struct{}),
	}
}

// Healthy reports whether the scheduler loop has ticked recently.
func (s *Scheduler) Healthy() bool {
	last := s.lastTickSec.Load()
	if last == 0 {
		return false
	}
	return time.Since(time.Unix(last, 0)) < 30*time.Second
}

// Run starts the scheduling and retention cleanup loops until ctx is cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	s.lastTickSec.Store(time.Now().Unix())
	sem := make(chan struct{}, s.maxConcurrency)

	checkTicker := time.NewTicker(5 * time.Second)
	defer checkTicker.Stop()

	cleanupTicker := time.NewTicker(1 * time.Hour)
	defer cleanupTicker.Stop()

	// Run an initial sweep immediately on boot.
	s.sweep(ctx, sem)

	for {
		select {
		case <-ctx.Done():
			return
		case <-checkTicker.C:
			s.lastTickSec.Store(time.Now().Unix())
			s.sweep(ctx, sem)
		case <-cleanupTicker.C:
			cutoff := time.Now().UTC().AddDate(0, 0, -s.retentionDays)
			deleted, err := s.store.PurgeOlderThan(ctx, cutoff)
			if err != nil {
				s.logger.Error("retention cleanup failed", "error", err)
			} else if deleted > 0 {
				s.logger.Info("purged expired check results", "deleted", deleted, "retention_days", s.retentionDays)
			}
		}
	}
}

// CheckNow executes an immediate probe for a single monitor.
func (s *Scheduler) CheckNow(ctx context.Context, monitorID string) (ProbeResult, error) {
	m, err := s.store.GetMonitor(ctx, monitorID)
	if err != nil {
		return ProbeResult{}, err
	}
	return s.executeOne(ctx, m), nil
}

func (s *Scheduler) sweep(ctx context.Context, sem chan struct{}) {
	monitors, err := s.store.ListMonitors(ctx)
	if err != nil {
		s.logger.Error("scheduler failed to list monitors", "error", err)
		return
	}

	now := time.Now().UTC()
	for _, m := range monitors {
		if !m.Enabled {
			continue
		}
		if m.LastCheckedAt != nil && now.Sub(*m.LastCheckedAt) < time.Duration(m.IntervalSeconds)*time.Second {
			continue
		}
		if !s.tryMarkInFlight(m.ID) {
			continue
		}

		monitor := m
		select {
		case sem <- struct{}{}:
			go func() {
				defer func() {
					<-sem
					s.unmarkInFlight(monitor.ID)
				}()
				s.executeOne(ctx, monitor)
			}()
		case <-ctx.Done():
			s.unmarkInFlight(monitor.ID)
			return
		}
	}
}

func (s *Scheduler) executeOne(ctx context.Context, m store.Monitor) ProbeResult {
	res := s.prober.Probe(ctx, m)

	checkStatus := store.StatusDown
	if res.Up {
		checkStatus = store.StatusUp
	}

	// Record check history.
	if _, err := s.store.InsertCheckResult(ctx, store.CheckResult{
		MonitorID:    m.ID,
		Status:       checkStatus,
		StatusCode:   res.StatusCode,
		LatencyMs:    res.LatencyMs,
		DNSMs:        res.DNSMs,
		TLSMs:        res.TLSMs,
		TTFBMs:       res.TTFBMs,
		ErrorMessage: res.ErrorMessage,
		SSLDaysLeft:  res.SSLDaysLeft,
		CheckedAt:    res.CheckedAt,
	}); err != nil {
		s.logger.Error("failed to insert check result", "monitor_id", m.ID, "error", err)
	}

	// Update Prometheus metrics.
	if s.metrics != nil {
		s.metrics.CheckDuration.WithLabelValues(m.ID, m.Name, checkStatus).Observe(float64(res.LatencyMs) / 1000.0)
		if res.SSLDaysLeft != nil {
			s.metrics.SSLExpiryDays.WithLabelValues(m.ID, m.Name).Set(float64(*res.SSLDaysLeft))
		}
	}

	newStatus := m.CurrentStatus
	consecutiveFailures := m.ConsecutiveFailures
	sslLastAlertDays := m.SSLLastAlertDays
	var eventsToDispatch []notifier.Event

	if res.Up {
		wasDown := m.CurrentStatus == store.StatusDown
		newStatus = store.StatusUp
		consecutiveFailures = 0

		if wasDown {
			resolved, err := s.store.ResolveOpenIncident(ctx, m.ID, res.CheckedAt)
			if err != nil {
				s.logger.Error("failed to resolve incident", "monitor_id", m.ID, "error", err)
			}
			var durSec int64
			if resolved != nil {
				durSec = resolved.DurationSeconds
			}
			eventsToDispatch = append(eventsToDispatch, notifier.Event{
				Type:        notifier.EventMonitorUp,
				MonitorID:   m.ID,
				MonitorName: m.Name,
				URL:         m.URL,
				Message:     fmt.Sprintf("Monitor recovered with HTTP %d (%dms)", res.StatusCode, res.LatencyMs),
				StatusCode:  res.StatusCode,
				LatencyMs:   res.LatencyMs,
				DurationSec: durSec,
				Timestamp:   res.CheckedAt,
			})
		}

		// Gradual SSL certificate expiration alerting.
		if res.SSLDaysLeft != nil && len(s.sslAlertDays) > 0 {
			daysLeft := *res.SSLDaysLeft
			maxThreshold := s.sslAlertDays[0]
			if daysLeft > maxThreshold {
				sslLastAlertDays = 0 // Certificate was renewed; reset alert state.
			} else {
				// Find the tightest crossed threshold.
				var matched int
				for _, th := range s.sslAlertDays {
					if daysLeft <= th {
						matched = th
					}
				}
				if matched > 0 && (sslLastAlertDays == 0 || matched < sslLastAlertDays) {
					sslLastAlertDays = matched
					dCopy := daysLeft
					eventsToDispatch = append(eventsToDispatch, notifier.Event{
						Type:        notifier.EventSSLExpiring,
						MonitorID:   m.ID,
						MonitorName: m.Name,
						URL:         m.URL,
						Message:     fmt.Sprintf("TLS certificate expires in %d day(s) (issuer: %s)", daysLeft, res.SSLIssuer),
						SSLDaysLeft: &dCopy,
						Timestamp:   res.CheckedAt,
					})
				}
			}
		}
	} else {
		consecutiveFailures++
		threshold := m.Retries + 1
		if consecutiveFailures >= threshold {
			newStatus = store.StatusDown
			_, created, err := s.store.OpenIncident(ctx, m.ID, m.Name, res.ErrorMessage, res.CheckedAt)
			if err != nil {
				s.logger.Error("failed to open incident", "monitor_id", m.ID, "error", err)
			}
			if created {
				eventsToDispatch = append(eventsToDispatch, notifier.Event{
					Type:        notifier.EventMonitorDown,
					MonitorID:   m.ID,
					MonitorName: m.Name,
					URL:         m.URL,
					Message:     res.ErrorMessage,
					StatusCode:  res.StatusCode,
					LatencyMs:   res.LatencyMs,
					Timestamp:   res.CheckedAt,
				})
			}
		}
	}

	if s.metrics != nil {
		val := 0.0
		if newStatus == store.StatusUp {
			val = 1.0
		}
		s.metrics.MonitorUp.WithLabelValues(m.ID, m.Name, m.GroupName).Set(val)
	}

	if err := s.store.UpdateMonitorProbeState(
		ctx, m.ID, newStatus, consecutiveFailures, res.CheckedAt,
		res.LatencyMs, res.StatusCode, res.ErrorMessage,
		res.SSLExpiresAt, res.SSLIssuer, sslLastAlertDays,
	); err != nil {
		s.logger.Error("failed to update monitor state", "monitor_id", m.ID, "error", err)
	}

	s.logger.Info("probe completed",
		"monitor_id", m.ID,
		"monitor_name", m.Name,
		"status", checkStatus,
		"state", newStatus,
		"status_code", res.StatusCode,
		"latency_ms", res.LatencyMs,
		"error", res.ErrorMessage,
	)

	if s.dispatcher != nil {
		for _, ev := range eventsToDispatch {
			s.dispatcher.Dispatch(ctx, ev)
		}
	}
	return res
}

func (s *Scheduler) tryMarkInFlight(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.inFlight[id]; exists {
		return false
	}
	s.inFlight[id] = struct{}{}
	return true
}

func (s *Scheduler) unmarkInFlight(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.inFlight, id)
}
