package notifier

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JeanRGW/PingLantern/internal/metrics"
	"github.com/JeanRGW/PingLantern/internal/store"
)

func TestAllSenders(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	var (
		discordHit  bool
		telegramHit bool
		resendHit   bool
		webhookHit  bool
		webhookSig  string
		webhookBody []byte
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/discord":
			discordHit = strings.Contains(string(body), "API Prod")
		case strings.HasPrefix(r.URL.Path, "/botTOKEN/sendMessage"):
			telegramHit = strings.Contains(string(body), "API Prod")
		case r.URL.Path == "/emails":
			resendHit = r.Header.Get("Authorization") == "Bearer re_test_key"
		case r.URL.Path == "/webhook":
			webhookHit = r.Header.Get("X-PingLantern-Event") == EventMonitorDown
			webhookSig = r.Header.Get("X-PingLantern-Signature")
			webhookBody = body
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := NewDispatcher(st, metrics.New(), slog.New(slog.NewTextHandler(io.Discard, nil)), true)
	ev := Event{
		Type:        EventMonitorDown,
		MonitorID:   "m1",
		MonitorName: "API Prod",
		URL:         "https://example.com",
		Message:     "unexpected status code 503",
		StatusCode:  503,
		Timestamp:   time.Now().UTC(),
	}

	channels := []store.NotificationChannel{
		{Name: "dc", Type: "discord", Enabled: true, Config: map[string]any{"webhook_url": srv.URL + "/discord"}},
		{Name: "tg", Type: "telegram", Enabled: true, Config: map[string]any{"bot_token": "TOKEN", "chat_id": "123", "api_base_url": srv.URL}},
		{Name: "re", Type: "resend", Enabled: true, Config: map[string]any{"api_key": "re_test_key", "from": "alerts@example.com", "to": "ops@example.com", "api_base_url": srv.URL}},
		{Name: "wh", Type: "webhook", Enabled: true, Config: map[string]any{"url": srv.URL + "/webhook", "secret": "supersecret"}},
	}

	for _, ch := range channels {
		if err := d.SendToChannel(ctx, ch, ev); err != nil {
			t.Fatalf("SendToChannel(%s): %v", ch.Type, err)
		}
	}

	if !discordHit || !telegramHit || !resendHit || !webhookHit {
		t.Fatalf("expected all senders to hit: discord=%v telegram=%v resend=%v webhook=%v",
			discordHit, telegramHit, resendHit, webhookHit)
	}

	mac := hmac.New(sha256.New, []byte("supersecret"))
	mac.Write(webhookBody)
	expectedSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if webhookSig != expectedSig {
		t.Fatalf("webhook signature mismatch: got %q want %q", webhookSig, expectedSig)
	}
}
