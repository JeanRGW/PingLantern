package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.db")

	st, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	if err := st.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	// Create monitor
	m, err := st.CreateMonitor(ctx, Monitor{
		Name:            "API Prod",
		URL:             "https://example.com/health",
		IntervalSeconds: 30,
		TimeoutSeconds:  5,
		ExpectedStatus:  200,
		Retries:         2,
		CheckSSL:        true,
		FollowRedirects: true,
		Public:          true,
		Enabled:         true,
		GroupName:       "Core",
	})
	if err != nil {
		t.Fatalf("CreateMonitor: %v", err)
	}

	// Record checks
	now := time.Now().UTC()
	days := 42
	for i := 0; i < 4; i++ {
		status := StatusUp
		if i == 1 {
			status = StatusDown
		}
		_, err := st.InsertCheckResult(ctx, CheckResult{
			MonitorID:   m.ID,
			Status:      status,
			StatusCode:  200,
			LatencyMs:   120,
			SSLDaysLeft: &days,
			CheckedAt:   now.Add(-time.Duration(i) * time.Minute),
		})
		if err != nil {
			t.Fatalf("InsertCheckResult: %v", err)
		}
	}

	pct, err := st.UptimePercentage(ctx, m.ID, now.Add(-1*time.Hour))
	if err != nil {
		t.Fatalf("UptimePercentage: %v", err)
	}
	if pct != 75.0 {
		t.Fatalf("expected 75.0 uptime, got %.2f", pct)
	}

	// Open & resolve incident
	inc, created, err := st.OpenIncident(ctx, m.ID, m.Name, "500 Internal Server Error", now.Add(-2*time.Minute))
	if err != nil || !created {
		t.Fatalf("OpenIncident: created=%v err=%v", created, err)
	}
	if inc.Status != "open" {
		t.Fatalf("expected open incident, got %s", inc.Status)
	}
	// Idempotent open
	_, created2, err := st.OpenIncident(ctx, m.ID, m.Name, "still down", now.Add(-1*time.Minute))
	if err != nil || created2 {
		t.Fatalf("expected second OpenIncident to be idempotent, created=%v err=%v", created2, err)
	}

	resolved, err := st.ResolveOpenIncident(ctx, m.ID, now)
	if err != nil || resolved == nil || resolved.Status != "resolved" {
		t.Fatalf("ResolveOpenIncident failed: %+v err=%v", resolved, err)
	}
	if resolved.DurationSeconds < 119 {
		t.Fatalf("expected duration >= 119s, got %d", resolved.DurationSeconds)
	}

	// Public status
	pub, err := st.ListPublicStatuses(ctx)
	if err != nil || len(pub) != 1 {
		t.Fatalf("ListPublicStatuses: len=%d err=%v", len(pub), err)
	}
	if len(pub[0].Bars) != 30 {
		t.Fatalf("expected 30 bars, got %d", len(pub[0].Bars))
	}

	// VacuumInto snapshot
	snapPath := filepath.Join(t.TempDir(), "snap.db")
	if err := st.VacuumInto(ctx, snapPath); err != nil {
		t.Fatalf("VacuumInto: %v", err)
	}
	snapStore, err := Open(ctx, snapPath)
	if err != nil {
		t.Fatalf("open snapshot: %v", err)
	}
	defer snapStore.Close()
	snapMonitors, err := snapStore.ListMonitors(ctx)
	if err != nil || len(snapMonitors) != 1 {
		t.Fatalf("expected 1 monitor in snapshot, got %d err=%v", len(snapMonitors), err)
	}
}
