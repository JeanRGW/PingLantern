package checker

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/JeanRGW/PingLantern/internal/metrics"
	"github.com/JeanRGW/PingLantern/internal/notifier"
	"github.com/JeanRGW/PingLantern/internal/store"
)

func TestProberHTTPAndKeyword(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","service":"pinglantern"}`))
	}))
	defer srv.Close()

	// Private IP blocking by default (SSRF protection)
	strictProber := NewProber(false)
	blocked := strictProber.Probe(context.Background(), store.Monitor{
		URL:            srv.URL,
		ExpectedStatus: 200,
		TimeoutSeconds: 5,
	})
	if blocked.Up {
		t.Fatalf("expected loopback URL to be blocked when AllowPrivateIPs=false")
	}

	// Allowed loopback probe
	prober := NewProber(true)
	okRes := prober.Probe(context.Background(), store.Monitor{
		URL:            srv.URL,
		ExpectedStatus: 200,
		Keyword:        `"status":"ok"`,
		TimeoutSeconds: 5,
	})
	if !okRes.Up {
		t.Fatalf("expected UP probe, got error: %s", okRes.ErrorMessage)
	}

	badKeyword := prober.Probe(context.Background(), store.Monitor{
		URL:            srv.URL,
		ExpectedStatus: 200,
		Keyword:        "missing-token",
		TimeoutSeconds: 5,
	})
	if badKeyword.Up {
		t.Fatalf("expected DOWN when keyword is missing")
	}
}

func TestProberTCPAndTargetValidation(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}
	defer ln.Close()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()

	// Blocked when AllowPrivateIPs=false
	strict := NewProber(false)
	blocked := strict.Probe(context.Background(), store.Monitor{
		Type:           store.MonitorTypeTCP,
		URL:            ln.Addr().String(),
		TimeoutSeconds: 5,
	})
	if blocked.Up {
		t.Fatalf("expected loopback TCP target to be blocked when AllowPrivateIPs=false")
	}

	// Succeeds when AllowPrivateIPs=true
	prober := NewProber(true)
	okRes := prober.Probe(context.Background(), store.Monitor{
		Type:           store.MonitorTypeTCP,
		URL:            ln.Addr().String(),
		TimeoutSeconds: 5,
	})
	if !okRes.Up {
		t.Fatalf("expected TCP probe UP, got error: %s", okRes.ErrorMessage)
	}

	// Validate IP/host target syntax
	if err := ValidateTarget(store.MonitorTypeTCP, "1.1.1.1:443"); err != nil {
		t.Fatalf("expected valid TCP IP:port, got %v", err)
	}
	if err := ValidateTarget(store.MonitorTypeTCP, "1.1.1.1"); err == nil {
		t.Fatalf("expected error for TCP target without port")
	}
	if err := ValidateTarget(store.MonitorTypePing, "1.1.1.1"); err != nil {
		t.Fatalf("expected valid ping IP, got %v", err)
	}
	if err := ValidateTarget(store.MonitorTypePing, "1.1.1.1:80"); err == nil {
		t.Fatalf("expected error for ping target with port")
	}
}

func TestSchedulerRetriesAndIncidentRecovery(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	var failTarget atomic.Bool
	failTarget.Store(true)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failTarget.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	var alerts []string
	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		alerts = append(alerts, r.Header.Get("X-PingLantern-Event"))
		w.WriteHeader(http.StatusOK)
	}))
	defer webhookSrv.Close()

	_, err = st.CreateChannel(ctx, store.NotificationChannel{
		Name:    "test-wh",
		Type:    "webhook",
		Enabled: true,
		Config:  map[string]any{"url": webhookSrv.URL},
	})
	if err != nil {
		t.Fatalf("CreateChannel: %v", err)
	}

	mon, err := st.CreateMonitor(ctx, store.Monitor{
		Name:            "Flaky Service",
		URL:             target.URL,
		ExpectedStatus:  200,
		Retries:         1, // requires 2 consecutive failures
		IntervalSeconds: 60,
		TimeoutSeconds:  5,
		Public:          true,
		Enabled:         true,
	})
	if err != nil {
		t.Fatalf("CreateMonitor: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := metrics.New()
	sched := NewScheduler(st, NewProber(true), notifier.NewDispatcher(st, m, logger, true), m, logger, 4, 30, []int{30, 14, 7, 1})

	// 1st failure: should NOT open incident yet
	if _, err := sched.CheckNow(ctx, mon.ID); err != nil {
		t.Fatalf("CheckNow 1: %v", err)
	}
	if len(alerts) != 0 {
		t.Fatalf("expected 0 alerts after 1st failure (retries=1), got %v", alerts)
	}

	// 2nd failure: should open incident and fire monitor_down
	if _, err := sched.CheckNow(ctx, mon.ID); err != nil {
		t.Fatalf("CheckNow 2: %v", err)
	}
	if len(alerts) != 1 || alerts[0] != notifier.EventMonitorDown {
		t.Fatalf("expected [monitor_down], got %v", alerts)
	}

	// Recovery: should resolve incident and fire monitor_up
	failTarget.Store(false)
	if _, err := sched.CheckNow(ctx, mon.ID); err != nil {
		t.Fatalf("CheckNow 3: %v", err)
	}
	if len(alerts) != 2 || alerts[1] != notifier.EventMonitorUp {
		t.Fatalf("expected [monitor_down monitor_up], got %v", alerts)
	}

	incs, err := st.ListIncidents(ctx, false, 10)
	if err != nil || len(incs) != 1 || incs[0].Status != "resolved" {
		t.Fatalf("expected 1 resolved incident, got %+v err=%v", incs, err)
	}
}
