package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"
)

// TelegramSender sends alerts via the Telegram Bot API.
type TelegramSender struct {
	BotToken string
	ChatID   string
	BaseURL  string // optional override for testing
	Client   *http.Client
}

func (s *TelegramSender) Send(ctx context.Context, ev Event) error {
	base := strings.TrimRight(s.BaseURL, "/")
	if base == "" {
		base = "https://api.telegram.org"
	}
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", base, s.BotToken)

	var b strings.Builder
	fmt.Fprintf(&b, "<b>%s</b>\n", html.EscapeString(formatTitle(ev)))
	if ev.URL != "" {
		fmt.Fprintf(&b, "URL: %s\n", html.EscapeString(ev.URL))
	}
	if ev.Message != "" {
		fmt.Fprintf(&b, "Details: %s\n", html.EscapeString(ev.Message))
	}
	if ev.DurationSec > 0 {
		fmt.Fprintf(&b, "Downtime: %s\n", (time.Duration(ev.DurationSec) * time.Second).String())
	}
	if ev.SSLDaysLeft != nil {
		fmt.Fprintf(&b, "SSL Expires In: %d days\n", *ev.SSLDaysLeft)
	}
	fmt.Fprintf(&b, "Time: %s", ev.Timestamp.UTC().Format(time.RFC3339))

	payload := map[string]any{
		"chat_id":                  s.ChatID,
		"text":                     b.String(),
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	client := s.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("telegram api returned HTTP %d", resp.StatusCode)
	}
	return nil
}
