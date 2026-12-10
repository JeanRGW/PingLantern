package config

import (
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	Addr            string
	DBPath          string
	PublicTitle     string
	LogLevel        string
	AdminPassword   string
	APIToken        string
	SessionSecret   []byte
	MaxConcurrency  int
	RetentionDays   int
	SSLAlertDays    []int
	AllowPrivateIPs bool
	MetricsToken    string
	TrustedProxies  []*net.IPNet
	Backup          BackupConfig
}

// BackupConfig configures scheduled SQLite VACUUM INTO snapshots to S3/R2.
type BackupConfig struct {
	Enabled         bool
	Interval        time.Duration
	RetentionCount  int
	Bucket          string
	Prefix          string
	Region          string
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
}

// Load reads environment variables and returns a validated Config.
func Load() (Config, error) {
	cfg := Config{
		Addr:            envString("PINGLANTERN_ADDR", ":8080"),
		DBPath:          envString("PINGLANTERN_DB_PATH", "./data/pinglantern.db"),
		PublicTitle:     envString("PINGLANTERN_PUBLIC_TITLE", "PingLantern Status"),
		LogLevel:        strings.ToLower(envString("PINGLANTERN_LOG_LEVEL", "info")),
		AdminPassword:   os.Getenv("PINGLANTERN_ADMIN_PASSWORD"),
		APIToken:        os.Getenv("PINGLANTERN_API_TOKEN"),
		MaxConcurrency:  envInt("PINGLANTERN_MAX_CONCURRENCY", 20),
		RetentionDays:   envInt("PINGLANTERN_RETENTION_DAYS", 30),
		SSLAlertDays:    envIntSlice("PINGLANTERN_SSL_ALERT_DAYS", []int{30, 14, 7, 1}),
		AllowPrivateIPs: envBool("PINGLANTERN_ALLOW_PRIVATE_IPS", false),
		MetricsToken:    os.Getenv("PINGLANTERN_METRICS_TOKEN"),
		Backup: BackupConfig{
			Enabled:         envBool("PINGLANTERN_BACKUP_ENABLED", false),
			Interval:        envDuration("PINGLANTERN_BACKUP_INTERVAL", 6*time.Hour),
			RetentionCount:  envInt("PINGLANTERN_BACKUP_RETENTION_COUNT", 28),
			Bucket:          os.Getenv("PINGLANTERN_BACKUP_BUCKET"),
			Prefix:          strings.Trim(envString("PINGLANTERN_BACKUP_PREFIX", "pinglantern/backups"), "/"),
			Region:          envString("PINGLANTERN_BACKUP_REGION", "auto"),
			Endpoint:        os.Getenv("PINGLANTERN_BACKUP_ENDPOINT"),
			AccessKeyID:     os.Getenv("PINGLANTERN_BACKUP_ACCESS_KEY_ID"),
			SecretAccessKey: os.Getenv("PINGLANTERN_BACKUP_SECRET_ACCESS_KEY"),
		},
	}

	if cfg.MaxConcurrency < 1 {
		cfg.MaxConcurrency = 1
	}
	if cfg.RetentionDays < 1 {
		cfg.RetentionDays = 1
	}
	if cfg.Backup.Interval < time.Minute {
		cfg.Backup.Interval = time.Minute
	}
	if cfg.Backup.RetentionCount < 1 {
		cfg.Backup.RetentionCount = 7
	}

	slices.SortFunc(cfg.SSLAlertDays, func(a, b int) int { return b - a })

	trusted, err := parseCIDRList(envString("PINGLANTERN_TRUSTED_PROXIES", "127.0.0.1/32,::1/128"))
	if err != nil {
		return Config{}, fmt.Errorf("PINGLANTERN_TRUSTED_PROXIES: %w", err)
	}
	cfg.TrustedProxies = trusted

	sessionRaw := strings.TrimSpace(os.Getenv("PINGLANTERN_SESSION_SECRET"))
	if sessionRaw == "" {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return Config{}, fmt.Errorf("generate session secret: %w", err)
		}
		cfg.SessionSecret = buf
	} else {
		cfg.SessionSecret = []byte(sessionRaw)
	}

	if cfg.Backup.Enabled {
		if cfg.Backup.Bucket == "" || cfg.Backup.AccessKeyID == "" || cfg.Backup.SecretAccessKey == "" {
			return Config{}, fmt.Errorf("backup enabled but PINGLANTERN_BACKUP_BUCKET, ACCESS_KEY_ID or SECRET_ACCESS_KEY is missing")
		}
	}

	return cfg, nil
}

// ValidateServerAuth ensures the HTTP server cannot start without admin credentials.
func (c Config) ValidateServerAuth() error {
	if c.AdminPassword == "" && c.APIToken == "" {
		return fmt.Errorf("admin authentication is required: set PINGLANTERN_ADMIN_PASSWORD or PINGLANTERN_API_TOKEN")
	}
	return nil
}

func envString(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func envDuration(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

func envIntSlice(key string, fallback []int) []int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	parts := strings.Split(v, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err == nil && n > 0 {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}

// parseCIDRList parses a comma-separated list of CIDRs or bare IPs.
func parseCIDRList(raw string) ([]*net.IPNet, error) {
	out := make([]*net.IPNet, 0)
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if !strings.Contains(p, "/") {
			ip := net.ParseIP(p)
			if ip == nil {
				return nil, fmt.Errorf("invalid IP or CIDR %q", p)
			}
			if ip.To4() != nil {
				p += "/32"
			} else {
				p += "/128"
			}
		}
		_, n, err := net.ParseCIDR(p)
		if err != nil {
			return nil, fmt.Errorf("invalid IP or CIDR %q", p)
		}
		out = append(out, n)
	}
	return out, nil
}
