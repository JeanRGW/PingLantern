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

// ResendSender delivers transactional email alerts via the Resend API.
type ResendSender struct {
	APIKey  string
	From    string
	To      string // comma-separated recipients
	BaseURL string // optional override for testing
	Client  *http.Client
}

func (s *ResendSender) Send(ctx context.Context, ev Event) error {
	base := strings.TrimRight(s.BaseURL, "/")
	if base == "" {
		base = "https://api.resend.com"
	}
	endpoint := base + "/emails"

	recipients := make([]string, 0)
	for _, r := range strings.Split(s.To, ",") {
		if trimmed := strings.TrimSpace(r); trimmed != "" {
			recipients = append(recipients, trimmed)
		}
	}
	if len(recipients) == 0 {
		return fmt.Errorf("resend: no valid recipients")
	}

	htmlBody := fmt.Sprintf(`
		<div style="font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; max-width: 560px; margin: 0 auto; padding: 24px; border: 1px solid #e5e7eb; border-radius: 10px;">
			<h2 style="margin-top: 0; color: #111827;">%s</h2>
			<p style="color: #374151; font-size: 15px;">%s</p>
			<table style="width: 100%%; border-collapse: collapse; margin-top: 16px; font-size: 14px;">
				<tr><td style="padding: 6px 0; color: #6b7280;">Monitor</td><td style="padding: 6px 0; font-weight: 600;">%s</td></tr>
				<tr><td style="padding: 6px 0; color: #6b7280;">URL</td><td style="padding: 6px 0;">%s</td></tr>
				<tr><td style="padding: 6px 0; color: #6b7280;">Timestamp (UTC)</td><td style="padding: 6px 0;">%s</td></tr>
			</table>
			<p style="margin-top: 24px; font-size: 12px; color: #9ca3af;">Sent by PingLantern Uptime &amp; SSL Monitor</p>
		</div>
	`,
		html.EscapeString(formatTitle(ev)),
		html.EscapeString(ev.Message),
		html.EscapeString(ev.MonitorName),
		html.EscapeString(ev.URL),
		ev.Timestamp.UTC().Format(time.RFC3339),
	)

	payload := map[string]any{
		"from":    s.From,
		"to":      recipients,
		"subject": fmt.Sprintf("[PingLantern] %s", formatTitle(ev)),
		"html":    htmlBody,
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
	req.Header.Set("Authorization", "Bearer "+s.APIKey)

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
		return fmt.Errorf("resend api returned HTTP %d", resp.StatusCode)
	}
	return nil
}
