package server

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/JeanRGW/PingLantern/internal/backup"
	"github.com/JeanRGW/PingLantern/internal/checker"
	"github.com/JeanRGW/PingLantern/internal/config"
	"github.com/JeanRGW/PingLantern/internal/metrics"
	"github.com/JeanRGW/PingLantern/internal/notifier"
	"github.com/JeanRGW/PingLantern/internal/store"
)

// Server wires HTTP API routes, metrics, healthchecks, and embedded SPA assets.
type Server struct {
	cfg        config.Config
	store      *store.Store
	scheduler  *checker.Scheduler
	dispatcher *notifier.Dispatcher
	metrics    *metrics.Metrics
	backup     *backup.Manager
	logger     *slog.Logger
	webFS        fs.FS
	mux          *http.ServeMux
	loginLimiter *ipRateLimiter
}

// New constructs a configured HTTP Server.
func New(
	cfg config.Config,
	st *store.Store,
	sched *checker.Scheduler,
	disp *notifier.Dispatcher,
	m *metrics.Metrics,
	bkp *backup.Manager,
	logger *slog.Logger,
	webFS fs.FS,
) *Server {
	s := &Server{
		cfg:        cfg,
		store:      st,
		scheduler:  sched,
		dispatcher: disp,
		metrics:    m,
		backup:     bkp,
		logger:     logger,
		webFS:        webFS,
		mux:          http.NewServeMux(),
		loginLimiter: newIPRateLimiter(5, time.Minute),
	}
	s.registerRoutes()
	return s
}

// Handler returns the root HTTP handler with security headers and request logging.
func (s *Server) Handler() http.Handler {
	return s.withMiddleware(s.mux)
}

func (s *Server) registerRoutes() {
	// Health & Observability
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /readyz", s.handleReadyz)
	if s.metrics != nil {
		promHandler := promhttp.HandlerFor(s.metrics.Registry, promhttp.HandlerOpts{})
		s.mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
			// Fail closed: metrics include private monitor names, so require a token.
			if s.cfg.MetricsToken == "" {
				writeError(w, http.StatusNotFound, "metrics disabled: set PINGLANTERN_METRICS_TOKEN")
				return
			}
			auth := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
			if !constantTimeEquals(auth, s.cfg.MetricsToken) {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			promHandler.ServeHTTP(w, r)
		})
	}

	// Auth
	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/auth/me", s.handleAuthMe)

	// Public Status API
	s.mux.HandleFunc("GET /api/public/status", s.handlePublicStatus)

	// Admin API
	s.mux.HandleFunc("GET /api/admin/monitors", s.requireAdmin(s.handleListMonitors))
	s.mux.HandleFunc("POST /api/admin/monitors", s.requireAdmin(s.handleCreateMonitor))
	s.mux.HandleFunc("PUT /api/admin/monitors/{id}", s.requireAdmin(s.handleUpdateMonitor))
	s.mux.HandleFunc("DELETE /api/admin/monitors/{id}", s.requireAdmin(s.handleDeleteMonitor))
	s.mux.HandleFunc("POST /api/admin/monitors/{id}/check", s.requireAdmin(s.handleCheckMonitorNow))
	s.mux.HandleFunc("GET /api/admin/monitors/{id}/checks", s.requireAdmin(s.handleListMonitorChecks))

	s.mux.HandleFunc("GET /api/admin/incidents", s.requireAdmin(s.handleListIncidents))

	s.mux.HandleFunc("GET /api/admin/channels", s.requireAdmin(s.handleListChannels))
	s.mux.HandleFunc("POST /api/admin/channels", s.requireAdmin(s.handleCreateChannel))
	s.mux.HandleFunc("PUT /api/admin/channels/{id}", s.requireAdmin(s.handleUpdateChannel))
	s.mux.HandleFunc("DELETE /api/admin/channels/{id}", s.requireAdmin(s.handleDeleteChannel))
	s.mux.HandleFunc("POST /api/admin/channels/{id}/test", s.requireAdmin(s.handleTestChannel))

	s.mux.HandleFunc("POST /api/admin/backup/run", s.requireAdmin(s.handleRunBackup))

	// Embedded React SPA
	if s.webFS != nil {
		s.mux.Handle("/", s.spaHandler())
	}
}

func (s *Server) spaHandler() http.Handler {
	fileServer := http.FileServer(http.FS(s.webFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "endpoint not found")
			return
		}
		clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if clean == "" || clean == "." {
			clean = "index.html"
		}
		if f, err := s.webFS.Open(clean); err == nil {
			_ = f.Close()
			if strings.HasPrefix(clean, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		// Fallback to index.html for client-side routes like /admin.
		data, err := fs.ReadFile(s.webFS, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")

		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		if !strings.HasPrefix(r.URL.Path, "/assets/") {
			s.logger.Info("http request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"duration_ms", time.Since(start).Milliseconds(),
			)
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
