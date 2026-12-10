package notifier

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/JeanRGW/PingLantern/internal/metrics"
	"github.com/JeanRGW/PingLantern/internal/netutil"
	"github.com/JeanRGW/PingLantern/internal/store"
)

const (
	EventMonitorDown = "monitor_down"
	EventMonitorUp   = "monitor_up"
	EventSSLExpiring = "ssl_expiring"
	EventTest        = "test"
)

// Event represents an alertable state change.
type Event struct {
	Type        string    `json:"type"`
	MonitorID   string    `json:"monitor_id"`
	MonitorName string    `json:"monitor_name"`
	URL         string    `json:"url"`
	Message     string    `json:"message"`
	StatusCode  int       `json:"status_code,omitempty"`
	LatencyMs   int64     `json:"latency_ms,omitempty"`
	DurationSec int64     `json:"duration_seconds,omitempty"`
	SSLDaysLeft *int      `json:"ssl_days_left,omitempty"`
	Timestamp   time.Time `json:"timestamp"`
}

// Sender sends a single Event to one external destination.
type Sender interface {
	Send(ctx context.Context, event Event) error
}

// Dispatcher routes events to all enabled notification channels.
type Dispatcher struct {
	store   *store.Store
	metrics *metrics.Metrics
	logger  *slog.Logger
	client  *http.Client
}

// NewDispatcher creates a Dispatcher with a shared HTTP client enforcing SSRF IP checks.
func NewDispatcher(st *store.Store, m *metrics.Metrics, logger *slog.Logger, allowPrivateIPs bool) *Dispatcher {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	transport := &http.Transport{
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ip, err := netutil.ResolveSafeIP(ctx, host, allowPrivateIPs)
			if err != nil {
				return nil, err
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		},
	}
	return &Dispatcher{
		store:   st,
		metrics: m,
		logger:  logger,
		client:  &http.Client{Timeout: 10 * time.Second, Transport: transport},
	}
}

// Dispatch loads all enabled channels and sends the event to each one.
func (d *Dispatcher) Dispatch(ctx context.Context, event Event) {
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	channels, err := d.store.ListChannels(ctx, true)
	if err != nil {
		d.logger.Error("failed to list notification channels", "error", err)
		return
	}
	for _, ch := range channels {
		if err := d.SendToChannel(ctx, ch, event); err != nil {
			d.logger.Error("notification delivery failed",
				"channel_id", ch.ID,
				"channel_type", ch.Type,
				"event_type", event.Type,
				"error", err,
			)
		}
	}
}

// SendToChannel dispatches an event to a specific channel (used for both live alerts and Test buttons).
func (d *Dispatcher) SendToChannel(ctx context.Context, ch store.NotificationChannel, event Event) error {
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	sender, err := d.buildSender(ch)
	if err != nil {
		d.recordMetric(ch.Type, event.Type, "error")
		return err
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(1 * time.Second):
			}
		}
		if err := sender.Send(ctx, event); err != nil {
			lastErr = err
			continue
		}
		d.recordMetric(ch.Type, event.Type, "success")
		return nil
	}
	d.recordMetric(ch.Type, event.Type, "error")
	return lastErr
}

func (d *Dispatcher) buildSender(ch store.NotificationChannel) (Sender, error) {
	switch ch.Type {
	case "discord":
		url := cfgString(ch.Config, "webhook_url")
		if url == "" {
			return nil, fmt.Errorf("discord channel %q missing webhook_url", ch.Name)
		}
		return &DiscordSender{WebhookURL: url, Client: d.client}, nil
	case "telegram":
		token := cfgString(ch.Config, "bot_token")
		chatID := cfgString(ch.Config, "chat_id")
		if token == "" || chatID == "" {
			return nil, fmt.Errorf("telegram channel %q missing bot_token or chat_id", ch.Name)
		}
		return &TelegramSender{
			BotToken: token,
			ChatID:   chatID,
			BaseURL:  cfgString(ch.Config, "api_base_url"),
			Client:   d.client,
		}, nil
	case "resend":
		apiKey := cfgString(ch.Config, "api_key")
		from := cfgString(ch.Config, "from")
		to := cfgString(ch.Config, "to")
		if apiKey == "" || from == "" || to == "" {
			return nil, fmt.Errorf("resend channel %q missing api_key, from, or to", ch.Name)
		}
		return &ResendSender{
			APIKey:  apiKey,
			From:    from,
			To:      to,
			BaseURL: cfgString(ch.Config, "api_base_url"),
			Client:  d.client,
		}, nil
	case "webhook":
		url := cfgString(ch.Config, "url")
		if url == "" {
			return nil, fmt.Errorf("webhook channel %q missing url", ch.Name)
		}
		return &WebhookSender{
			URL:    url,
			Secret: cfgString(ch.Config, "secret"),
			Client: d.client,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported channel type %q", ch.Type)
	}
}

func (d *Dispatcher) recordMetric(chType, eventType, result string) {
	if d.metrics != nil {
		d.metrics.AlertsSent.WithLabelValues(chType, eventType, result).Inc()
	}
}

func cfgString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return fmt.Sprintf("%v", v)
	}
	return s
}

func formatTitle(ev Event) string {
	switch ev.Type {
	case EventMonitorDown:
		return fmt.Sprintf("DOWN: %s", ev.MonitorName)
	case EventMonitorUp:
		return fmt.Sprintf("RECOVERED: %s", ev.MonitorName)
	case EventSSLExpiring:
		return fmt.Sprintf("SSL EXPIRING: %s", ev.MonitorName)
	default:
		return fmt.Sprintf("PingLantern Alert: %s", ev.MonitorName)
	}
}
