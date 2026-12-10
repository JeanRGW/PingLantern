package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var ErrNotFound = errors.New("not found")

// CreateMonitor inserts a new monitor and returns it.
func (s *Store) CreateMonitor(ctx context.Context, m Monitor) (Monitor, error) {
	if m.ID == "" {
		m.ID = uuid.NewString()
	}
	if m.Type == "" {
		m.Type = MonitorTypeHTTP
	}
	if m.Method == "" {
		m.Method = "GET"
	}
	if m.IntervalSeconds < 10 {
		m.IntervalSeconds = 60
	}
	if m.TimeoutSeconds < 1 {
		m.TimeoutSeconds = 10
	}
	if m.ExpectedStatus == 0 {
		m.ExpectedStatus = 200
	}
	if m.Retries < 0 {
		m.Retries = 0
	}
	if m.GroupName == "" {
		m.GroupName = "General"
	}
	if m.Headers == nil {
		m.Headers = map[string]string{}
	}
	if m.CurrentStatus == "" {
		m.CurrentStatus = StatusUnknown
	}

	headersJSON, err := json.Marshal(m.Headers)
	if err != nil {
		return Monitor{}, fmt.Errorf("marshal headers: %w", err)
	}

	now := time.Now().UTC()
	m.CreatedAt = now
	m.UpdatedAt = now

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO monitors (
			id, name, type, url, method, interval_seconds, timeout_seconds,
			expected_status, keyword, retries, check_ssl, follow_redirects,
			public, enabled, group_name, headers_json, current_status,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		m.ID, m.Name, m.Type, m.URL, m.Method, m.IntervalSeconds, m.TimeoutSeconds,
		m.ExpectedStatus, m.Keyword, m.Retries, boolToInt(m.CheckSSL), boolToInt(m.FollowRedirects),
		boolToInt(m.Public), boolToInt(m.Enabled), m.GroupName, string(headersJSON), m.CurrentStatus,
		now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano),
	)
	if err != nil {
		return Monitor{}, fmt.Errorf("insert monitor: %w", err)
	}
	return m, nil
}

// UpdateMonitor updates editable monitor fields.
func (s *Store) UpdateMonitor(ctx context.Context, m Monitor) (Monitor, error) {
	existing, err := s.GetMonitor(ctx, m.ID)
	if err != nil {
		return Monitor{}, err
	}
	if m.Type == "" {
		m.Type = existing.Type
	}
	if m.Method == "" {
		m.Method = existing.Method
	}
	if m.IntervalSeconds < 10 {
		m.IntervalSeconds = existing.IntervalSeconds
	}
	if m.TimeoutSeconds < 1 {
		m.TimeoutSeconds = existing.TimeoutSeconds
	}
	if m.ExpectedStatus == 0 {
		m.ExpectedStatus = existing.ExpectedStatus
	}
	if m.GroupName == "" {
		m.GroupName = "General"
	}
	if m.Headers == nil {
		m.Headers = map[string]string{}
	}
	headersJSON, err := json.Marshal(m.Headers)
	if err != nil {
		return Monitor{}, fmt.Errorf("marshal headers: %w", err)
	}

	now := time.Now().UTC()
	_, err = s.db.ExecContext(ctx, `
		UPDATE monitors SET
			name = ?, type = ?, url = ?, method = ?, interval_seconds = ?, timeout_seconds = ?,
			expected_status = ?, keyword = ?, retries = ?, check_ssl = ?, follow_redirects = ?,
			public = ?, enabled = ?, group_name = ?, headers_json = ?, updated_at = ?
		WHERE id = ?
	`,
		m.Name, m.Type, m.URL, m.Method, m.IntervalSeconds, m.TimeoutSeconds,
		m.ExpectedStatus, m.Keyword, m.Retries, boolToInt(m.CheckSSL), boolToInt(m.FollowRedirects),
		boolToInt(m.Public), boolToInt(m.Enabled), m.GroupName, string(headersJSON),
		now.Format(time.RFC3339Nano), m.ID,
	)
	if err != nil {
		return Monitor{}, fmt.Errorf("update monitor: %w", err)
	}
	return s.GetMonitor(ctx, m.ID)
}

// DeleteMonitor removes a monitor and its cascaded check history & incidents.
func (s *Store) DeleteMonitor(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM monitors WHERE id = ?", id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// GetMonitor fetches a single monitor by ID.
func (s *Store) GetMonitor(ctx context.Context, id string) (Monitor, error) {
	row := s.db.QueryRowContext(ctx, selectMonitorColumns+" WHERE id = ?", id)
	m, err := scanMonitor(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Monitor{}, ErrNotFound
	}
	return m, err
}

// ListMonitors returns all monitors ordered by group and name.
func (s *Store) ListMonitors(ctx context.Context) ([]Monitor, error) {
	rows, err := s.db.QueryContext(ctx, selectMonitorColumns+" ORDER BY group_name ASC, name ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Monitor, 0)
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// UpdateMonitorProbeState persists the latest check outcome on the monitor row.
func (s *Store) UpdateMonitorProbeState(
	ctx context.Context,
	id string,
	status string,
	consecutiveFailures int,
	checkedAt time.Time,
	latencyMs int64,
	statusCode int,
	lastErr string,
	sslExpiresAt *time.Time,
	sslIssuer string,
	sslLastAlertDays int,
) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE monitors SET
			current_status = ?,
			consecutive_failures = ?,
			last_checked_at = ?,
			last_latency_ms = ?,
			last_status_code = ?,
			last_error = ?,
			ssl_expires_at = ?,
			ssl_issuer = ?,
			ssl_last_alert_days = ?,
			updated_at = ?
		WHERE id = ?
	`,
		status, consecutiveFailures, checkedAt.UTC().Format(time.RFC3339Nano),
		latencyMs, statusCode, lastErr, formatTime(sslExpiresAt), sslIssuer,
		sslLastAlertDays, time.Now().UTC().Format(time.RFC3339Nano), id,
	)
	return err
}

// ListPublicStatuses returns sanitized monitor summaries with uptime % and 24h heartbeat bars.
func (s *Store) ListPublicStatuses(ctx context.Context) ([]PublicMonitorStatus, error) {
	monitors, err := s.ListMonitors(ctx)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	out := make([]PublicMonitorStatus, 0, len(monitors))
	for _, m := range monitors {
		if !m.Public || !m.Enabled {
			continue
		}
		up24, err := s.UptimePercentage(ctx, m.ID, now.Add(-24*time.Hour))
		if err != nil {
			return nil, err
		}
		up30, err := s.UptimePercentage(ctx, m.ID, now.Add(-30*24*time.Hour))
		if err != nil {
			return nil, err
		}
		bars, err := s.HeartbeatBars(ctx, m.ID, 30, 48*time.Minute)
		if err != nil {
			return nil, err
		}
		out = append(out, PublicMonitorStatus{
			ID:            m.ID,
			Name:          m.Name,
			Type:          m.Type,
			GroupName:     m.GroupName,
			CurrentStatus: m.CurrentStatus,
			LastLatencyMs: m.LastLatencyMs,
			LastCheckedAt: m.LastCheckedAt,
			SSLExpiresAt:  m.SSLExpiresAt,
			Uptime24h:     up24,
			Uptime30d:     up30,
			Bars:          bars,
		})
	}
	return out, nil
}

const selectMonitorColumns = `
SELECT
	id, name, type, url, method, interval_seconds, timeout_seconds,
	expected_status, keyword, retries, check_ssl, follow_redirects,
	public, enabled, group_name, headers_json, current_status,
	consecutive_failures, last_checked_at, last_latency_ms, last_status_code,
	last_error, ssl_expires_at, ssl_issuer, ssl_last_alert_days,
	created_at, updated_at
FROM monitors`

type scannable interface {
	Scan(dest ...any) error
}

func scanMonitor(row scannable) (Monitor, error) {
	var (
		m                                              Monitor
		checkSSL, followRedirects, public, enabled     int
		headersRaw                                     string
		lastCheckedRaw, sslExpiresRaw, createdRaw, upd sql.NullString
	)
	err := row.Scan(
		&m.ID, &m.Name, &m.Type, &m.URL, &m.Method, &m.IntervalSeconds, &m.TimeoutSeconds,
		&m.ExpectedStatus, &m.Keyword, &m.Retries, &checkSSL, &followRedirects,
		&public, &enabled, &m.GroupName, &headersRaw, &m.CurrentStatus,
		&m.ConsecutiveFailures, &lastCheckedRaw, &m.LastLatencyMs, &m.LastStatusCode,
		&m.LastError, &sslExpiresRaw, &m.SSLIssuer, &m.SSLLastAlertDays,
		&createdRaw, &upd,
	)
	if err != nil {
		return Monitor{}, err
	}
	m.CheckSSL = checkSSL == 1
	m.FollowRedirects = followRedirects == 1
	m.Public = public == 1
	m.Enabled = enabled == 1
	m.Headers = map[string]string{}
	if headersRaw != "" {
		_ = json.Unmarshal([]byte(headersRaw), &m.Headers)
	}
	m.LastCheckedAt = parseTime(lastCheckedRaw)
	m.SSLExpiresAt = parseTime(sslExpiresRaw)
	if t := parseTime(createdRaw); t != nil {
		m.CreatedAt = *t
	}
	if t := parseTime(upd); t != nil {
		m.UpdatedAt = *t
	}
	return m, nil
}
