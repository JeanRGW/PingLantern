package server

import (
	"net/http"
	"time"

	"github.com/JeanRGW/PingLantern/internal/store"
)

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "not_ready",
			"reason": "database unreachable",
		})
		return
	}
	if s.scheduler != nil && !s.scheduler.Healthy() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "not_ready",
			"reason": "scheduler not healthy",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
}

func (s *Server) handlePublicStatus(w http.ResponseWriter, r *http.Request) {
	monitors, err := s.store.ListPublicStatuses(r.Context())
	if err != nil {
		s.logger.Error("list public statuses failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to load status")
		return
	}
	incidents, err := s.store.ListIncidents(r.Context(), true, 15)
	if err != nil {
		s.logger.Error("list public incidents failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to load incidents")
		return
	}

	overall := "operational"
	downCount := 0
	for _, m := range monitors {
		if m.CurrentStatus == store.StatusDown {
			downCount++
		}
	}
	switch {
	case len(monitors) > 0 && downCount == len(monitors):
		overall = "major_outage"
	case downCount > 0:
		overall = "degraded"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"title":          s.cfg.PublicTitle,
		"overall_status": overall,
		"generated_at":   time.Now().UTC().Format(time.RFC3339),
		"monitors":       monitors,
		"incidents":      incidents,
	})
}
