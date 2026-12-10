package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/JeanRGW/PingLantern/internal/checker"
	"github.com/JeanRGW/PingLantern/internal/config"
	"github.com/JeanRGW/PingLantern/internal/metrics"
	"github.com/JeanRGW/PingLantern/internal/notifier"
	"github.com/JeanRGW/PingLantern/internal/store"
)

func TestServerAuthAndMonitorCRUD(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	cfg := config.Config{
		PublicTitle:   "PingLantern Test",
		AdminPassword: "secret-password",
		SessionSecret: []byte("test-session-secret"),
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := metrics.New()
	disp := notifier.NewDispatcher(st, m, logger)
	sched := checker.NewScheduler(st, checker.NewProber(true), disp, m, logger, 4, 30, []int{30, 7})

	srv := New(cfg, st, sched, disp, m, nil, logger, nil)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Public healthz & status work without auth
	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz failed: resp=%v err=%v", resp, err)
	}
	resp.Body.Close()

	resp, err = http.Get(ts.URL + "/api/public/status")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/public/status failed: resp=%v err=%v", resp, err)
	}
	resp.Body.Close()

	// 2. Admin endpoint rejects unauthenticated requests
	resp, err = http.Get(ts.URL + "/api/admin/monitors")
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated admin request, got %v err=%v", resp, err)
	}
	resp.Body.Close()

	// 3. Login via cookie
	loginBody, _ := json.Marshal(map[string]string{"password": "secret-password"})
	resp, err = http.Post(ts.URL+"/api/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/auth/login failed: %v err=%v", resp, err)
	}
	cookies := resp.Cookies()
	resp.Body.Close()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie on login")
	}

	// 4. Create monitor using session cookie
	createPayload := `{"name":"Main Site","url":"https://example.com","interval_seconds":30,"expected_status":200,"public":true,"enabled":true,"check_ssl":true,"follow_redirects":true}`
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/admin/monitors", bytes.NewBufferString(createPayload))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookies[0])

	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/admin/monitors failed: status=%v err=%v", resp.StatusCode, err)
	}
	var created store.Monitor
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if created.ID == "" || created.Name != "Main Site" {
		t.Fatalf("unexpected created monitor: %+v", created)
	}

	// 5. Metrics endpoint returns Prometheus exposition format
	resp, err = http.Get(ts.URL + "/metrics")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /metrics failed: %v err=%v", resp, err)
	}
	resp.Body.Close()
}
