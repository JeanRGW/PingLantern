package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// DiscordSender delivers rich embeds to a Discord Webhook URL.
type DiscordSender struct {
	WebhookURL string
	Client     *http.Client
}

func (s *DiscordSender) Send(ctx context.Context, ev Event) error {
	color := 0x3b82f6 // blue
	switch ev.Type {
	case EventMonitorDown:
		color = 0xef4444 // red
	case EventMonitorUp:
		color = 0x22c55e // green
	case EventSSLExpiring:
		color = 0xf59e0b // amber
	}

	fields := []map[string]any{
		{"name": "URL", "value": ev.URL, "inline": false},
	}
	if ev.StatusCode > 0 {
		fields = append(fields, map[string]any{"name": "Status Code", "value": fmt.Sprintf("%d", ev.StatusCode), "inline": true})
	}
	if ev.LatencyMs > 0 {
		fields = append(fields, map[string]any{"name": "Latency", "value": fmt.Sprintf("%dms", ev.LatencyMs), "inline": true})
	}
	if ev.DurationSec > 0 {
		fields = append(fields, map[string]any{"name": "Downtime", "value": (time.Duration(ev.DurationSec) * time.Second).String(), "inline": true})
	}
	if ev.SSLDaysLeft != nil {
		fields = append(fields, map[string]any{"name": "SSL Days Left", "value": fmt.Sprintf("%d days", *ev.SSLDaysLeft), "inline": true})
	}

	payload := map[string]any{
		"username": "PingLantern",
		"embeds": []map[string]any{
			{
				"title":       formatTitle(ev),
				"description": ev.Message,
				"color":       color,
				"fields":      fields,
				"timestamp":   ev.Timestamp.UTC().Format(time.RFC3339),
				"footer":      map[string]string{"text": "PingLantern Uptime & SSL Monitor"},
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.WebhookURL, bytes.NewReader(body))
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
		return fmt.Errorf("discord webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}
