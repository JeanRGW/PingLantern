package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics holds all Prometheus instruments exposed by PingLantern.
type Metrics struct {
	Registry            *prometheus.Registry
	MonitorUp           *prometheus.GaugeVec
	CheckDuration       *prometheus.HistogramVec
	SSLExpiryDays       *prometheus.GaugeVec
	AlertsSent          *prometheus.CounterVec
	LastBackupTimestamp prometheus.Gauge
	BackupRunsTotal     *prometheus.CounterVec
}

// New creates an isolated Prometheus registry with PingLantern metrics + Go/process collectors.
func New() *Metrics {
	reg := prometheus.NewRegistry()
	f := promauto.With(reg)

	return &Metrics{
		Registry: reg,
		MonitorUp: f.NewGaugeVec(prometheus.GaugeOpts{
			Name: "pinglantern_monitor_up",
			Help: "Current monitor status (1 = up, 0 = down).",
		}, []string{"monitor_id", "monitor_name", "group"}),
		CheckDuration: f.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "pinglantern_check_duration_seconds",
			Help:    "HTTP(S) probe duration in seconds.",
			Buckets: []float64{0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		}, []string{"monitor_id", "monitor_name", "status"}),
		SSLExpiryDays: f.NewGaugeVec(prometheus.GaugeOpts{
			Name: "pinglantern_ssl_expiry_days",
			Help: "Days remaining until the TLS certificate expires.",
		}, []string{"monitor_id", "monitor_name"}),
		AlertsSent: f.NewCounterVec(prometheus.CounterOpts{
			Name: "pinglantern_alerts_sent_total",
			Help: "Total number of alert notifications dispatched.",
		}, []string{"channel_type", "event_type", "result"}),
		LastBackupTimestamp: f.NewGauge(prometheus.GaugeOpts{
			Name: "pinglantern_last_backup_timestamp_seconds",
			Help: "Unix timestamp of the last successful SQLite S3/R2 snapshot backup.",
		}),
		BackupRunsTotal: f.NewCounterVec(prometheus.CounterOpts{
			Name: "pinglantern_backup_runs_total",
			Help: "Total number of SQLite snapshot backup attempts.",
		}, []string{"result"}),
	}
}
