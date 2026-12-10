package store

import "time"

const (
	StatusUp      = "up"
	StatusDown    = "down"
	StatusUnknown = "unknown"

	MonitorTypeHTTP = "http"
	MonitorTypeTCP  = "tcp"
	MonitorTypePing = "ping"
)

// Monitor represents a configured HTTP(S), TCP, or ICMP Ping target.
type Monitor struct {
	ID                  string            `json:"id"`
	Name                string            `json:"name"`
	Type                string            `json:"type"` // http | tcp | ping
	URL                 string            `json:"url"`  // URL, host:port, or IP/host depending on Type
	Method              string            `json:"method"`
	IntervalSeconds     int               `json:"interval_seconds"`
	TimeoutSeconds      int               `json:"timeout_seconds"`
	ExpectedStatus      int               `json:"expected_status"`
	Keyword             string            `json:"keyword"`
	Retries             int               `json:"retries"`
	CheckSSL            bool              `json:"check_ssl"`
	FollowRedirects     bool              `json:"follow_redirects"`
	Public              bool              `json:"public"`
	Enabled             bool              `json:"enabled"`
	GroupName           string            `json:"group_name"`
	Headers             map[string]string `json:"headers"`
	CurrentStatus       string            `json:"current_status"`
	ConsecutiveFailures int               `json:"consecutive_failures"`
	LastCheckedAt       *time.Time        `json:"last_checked_at,omitempty"`
	LastLatencyMs       int64             `json:"last_latency_ms"`
	LastStatusCode      int               `json:"last_status_code"`
	LastError           string            `json:"last_error,omitempty"`
	SSLExpiresAt        *time.Time        `json:"ssl_expires_at,omitempty"`
	SSLIssuer           string            `json:"ssl_issuer,omitempty"`
	SSLLastAlertDays    int               `json:"ssl_last_alert_days"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}

// CheckResult stores a single probe execution.
type CheckResult struct {
	ID           int64     `json:"id"`
	MonitorID    string    `json:"monitor_id"`
	Status       string    `json:"status"`
	StatusCode   int       `json:"status_code"`
	LatencyMs    int64     `json:"latency_ms"`
	DNSMs        int64     `json:"dns_ms"`
	TLSMs        int64     `json:"tls_ms"`
	TTFBMs       int64     `json:"ttfb_ms"`
	ErrorMessage string    `json:"error_message,omitempty"`
	SSLDaysLeft  *int      `json:"ssl_days_left,omitempty"`
	CheckedAt    time.Time `json:"checked_at"`
}

// Incident tracks a downtime period from open to resolved.
type Incident struct {
	ID              int64      `json:"id"`
	MonitorID       string     `json:"monitor_id"`
	MonitorName     string     `json:"monitor_name"`
	Status          string     `json:"status"` // open | resolved
	Cause           string     `json:"cause"`
	StartedAt       time.Time  `json:"started_at"`
	ResolvedAt      *time.Time `json:"resolved_at,omitempty"`
	DurationSeconds int64      `json:"duration_seconds"`
}

// NotificationChannel represents an external alerting destination.
type NotificationChannel struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Type      string         `json:"type"` // discord | telegram | resend | webhook
	Config    map[string]any `json:"config"`
	Enabled   bool           `json:"enabled"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// HeartbeatBar summarizes uptime for a time bucket (used on the public status page).
type HeartbeatBar struct {
	BucketStart time.Time `json:"bucket_start"`
	Total       int       `json:"total"`
	Up          int       `json:"up"`
	Down        int       `json:"down"`
	AvgLatency  int64     `json:"avg_latency_ms"`
	Status      string    `json:"status"` // up | degraded | down | empty
}

// PublicMonitorStatus is the safe public payload for the status page.
type PublicMonitorStatus struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Type          string         `json:"type"`
	GroupName     string         `json:"group_name"`
	CurrentStatus string         `json:"current_status"`
	LastLatencyMs int64          `json:"last_latency_ms"`
	LastCheckedAt *time.Time     `json:"last_checked_at,omitempty"`
	SSLExpiresAt  *time.Time     `json:"ssl_expires_at,omitempty"`
	Uptime24h     float64        `json:"uptime_24h"`
	Uptime30d     float64        `json:"uptime_30d"`
	Bars          []HeartbeatBar `json:"bars"`
}
