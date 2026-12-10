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
	disp := notifier.NewDispatcher(st, m, logger, true)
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

func TestSecurityAuthHardening(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("fails closed when no credentials are configured", func(t *testing.T) {
		srv := New(config.Config{}, st, nil, nil, nil, nil, logger, nil)
		ts := httptest.NewServer(srv.Handler())
		defer ts.Close()

		resp, err := http.Get(ts.URL + "/api/admin/monitors")
		if err != nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 when creds empty, got %v err=%v", resp, err)
		}
		resp.Body.Close()

		resp, err = http.Post(ts.URL+"/api/auth/login", "application/json", bytes.NewBufferString(`{"password":""}`))
		if err != nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 on login when creds empty, got %v err=%v", resp, err)
		}
		resp.Body.Close()
	})

	t.Run("APIToken-only config rejects password login bypass", func(t *testing.T) {
		cfg := config.Config{
			APIToken:      "api-secret-token",
			SessionSecret: []byte("session-secret"),
		}
		srv := New(cfg, st, nil, nil, nil, nil, logger, nil)
		ts := httptest.NewServer(srv.Handler())
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/auth/login", "application/json", bytes.NewBufferString(`{}`))
		if err != nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 on login with APIToken-only config, got %v err=%v", resp, err)
		}
		resp.Body.Close()

		// Valid Bearer APIToken succeeds
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/admin/monitors", nil)
		req.Header.Set("Authorization", "Bearer api-secret-token")
		resp, err = http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 with valid APIToken, got %v err=%v", resp, err)
		}
		resp.Body.Close()
	})

	t.Run("AdminPassword is not accepted as Bearer token", func(t *testing.T) {
		cfg := config.Config{
			AdminPassword: "admin-only-password",
			SessionSecret: []byte("session-secret"),
		}
		srv := New(cfg, st, nil, nil, nil, nil, logger, nil)
		ts := httptest.NewServer(srv.Handler())
		defer ts.Close()

		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/admin/monitors", nil)
		req.Header.Set("Authorization", "Bearer admin-only-password")
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 when using AdminPassword as Bearer token, got %v err=%v", resp, err)
		}
		resp.Body.Close()
	})

	t.Run("login endpoint enforces per-IP rate limiting", func(t *testing.T) {
		cfg := config.Config{
			AdminPassword: "real-password",
			SessionSecret: []byte("session-secret"),
		}
		srv := New(cfg, st, nil, nil, nil, nil, logger, nil)
		ts := httptest.NewServer(srv.Handler())
		defer ts.Close()

		for i := 0; i < 5; i++ {
			resp, err := http.Post(ts.URL+"/api/auth/login", "application/json", bytes.NewBufferString(`{"password":"wrong"}`))
			if err != nil || resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("attempt %d: expected 401, got %v err=%v", i+1, resp, err)
			}
			resp.Body.Close()
		}

		resp, err := http.Post(ts.URL+"/api/auth/login", "application/json", bytes.NewBufferString(`{"password":"real-password"}`))
		if err != nil || resp.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("expected 429 after rate limit exceeded, got %v err=%v", resp, err)
		}
		resp.Body.Close()
	})
}

func TestChannelSecretsWriteOnly(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	cfg := config.Config{
		APIToken:      "test-token",
		SessionSecret: []byte("test-session-secret"),
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := New(cfg, st, nil, nil, nil, nil, logger, nil)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	doReq := func(method, path, body string) *http.Response {
		req, _ := http.NewRequest(method, ts.URL+path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer test-token")
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		return resp
	}

	// 1. Create telegram channel with bot_token
	resp := doReq(http.MethodPost, "/api/admin/channels", `{
		"name": "Ops Telegram",
		"type": "telegram",
		"enabled": true,
		"config": {"bot_token": "123:SUPER_SECRET", "chat_id": "99999"}
	}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}
	var created store.NotificationChannel
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if _, leaked := created.Config["bot_token"]; leaked {
		t.Fatalf("POST response leaked bot_token: %+v", created.Config)
	}
	if created.Config["chat_id"] != "99999" {
		t.Fatalf("expected chat_id preserved in response, got %+v", created.Config)
	}

	// 2. GET channels never exposes bot_token
	resp = doReq(http.MethodGet, "/api/admin/channels", "")
	var listRes struct {
		Channels []store.NotificationChannel `json:"channels"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&listRes)
	resp.Body.Close()
	if len(listRes.Channels) != 1 {
		t.Fatalf("expected 1 channel, got %d", len(listRes.Channels))
	}
	if _, leaked := listRes.Channels[0].Config["bot_token"]; leaked {
		t.Fatalf("GET response leaked bot_token: %+v", listRes.Channels[0].Config)
	}

	// 3. PUT without bot_token preserves existing saved secret in DB
	resp = doReq(http.MethodPut, "/api/admin/channels/"+created.ID, `{
		"name": "Ops Telegram Renamed",
		"type": "telegram",
		"enabled": true,
		"config": {"chat_id": "88888", "bot_token": ""}
	}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on update, got %d", resp.StatusCode)
	}
	var updated store.NotificationChannel
	_ = json.NewDecoder(resp.Body).Decode(&updated)
	resp.Body.Close()
	if _, leaked := updated.Config["bot_token"]; leaked {
		t.Fatalf("PUT response leaked bot_token: %+v", updated.Config)
	}

	stored, err := st.GetChannel(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetChannel failed: %v", err)
	}
	if stored.Config["bot_token"] != "123:SUPER_SECRET" {
		t.Fatalf("expected saved bot_token to be preserved, got %q", stored.Config["bot_token"])
	}
	if stored.Config["chat_id"] != "88888" {
		t.Fatalf("expected chat_id updated to 88888, got %q", stored.Config["chat_id"])
	}

	// 4. PUT with new non-empty bot_token overwrites it
	resp = doReq(http.MethodPut, "/api/admin/channels/"+created.ID, `{
		"name": "Ops Telegram Renamed",
		"type": "telegram",
		"enabled": true,
		"config": {"chat_id": "88888", "bot_token": "456:NEW_SECRET"}
	}`)
	resp.Body.Close()
	stored, _ = st.GetChannel(ctx, created.ID)
	if stored.Config["bot_token"] != "456:NEW_SECRET" {
		t.Fatalf("expected saved bot_token overwritten, got %q", stored.Config["bot_token"])
	}
}
