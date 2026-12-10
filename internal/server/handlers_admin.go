package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/JeanRGW/PingLantern/internal/checker"
	"github.com/JeanRGW/PingLantern/internal/notifier"
	"github.com/JeanRGW/PingLantern/internal/store"
)

func (s *Server) handleListMonitors(w http.ResponseWriter, r *http.Request) {
	monitors, err := s.store.ListMonitors(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list monitors")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"monitors": monitors})
}

func (s *Server) handleCreateMonitor(w http.ResponseWriter, r *http.Request) {
	var req store.Monitor
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Type = checker.NormalizeMonitorType(req.Type)
	req.URL = strings.TrimSpace(req.URL)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if err := checker.ValidateTarget(req.Type, req.URL); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	created, err := s.store.CreateMonitor(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create monitor")
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateMonitor(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req store.Monitor
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	req.ID = id
	req.Name = strings.TrimSpace(req.Name)
	req.Type = checker.NormalizeMonitorType(req.Type)
	req.URL = strings.TrimSpace(req.URL)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if err := checker.ValidateTarget(req.Type, req.URL); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	updated, err := s.store.UpdateMonitor(r.Context(), req)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "monitor not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update monitor")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteMonitor(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.DeleteMonitor(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "monitor not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete monitor")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCheckMonitorNow(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.scheduler == nil {
		writeError(w, http.StatusServiceUnavailable, "scheduler unavailable")
		return
	}
	res, err := s.scheduler.CheckNow(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "monitor not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListMonitorChecks(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	checks, err := s.store.ListCheckResults(r.Context(), id, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list checks")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"checks": checks})
}

func (s *Server) handleListIncidents(w http.ResponseWriter, r *http.Request) {
	incidents, err := s.store.ListIncidents(r.Context(), false, 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list incidents")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"incidents": incidents})
}

var channelSecretKeys = map[string]bool{
	"webhook_url": true,
	"bot_token":   true,
	"api_key":     true,
	"secret":      true,
}

func sanitizeChannel(ch store.NotificationChannel) store.NotificationChannel {
	clean := make(map[string]any, len(ch.Config))
	for k, v := range ch.Config {
		if channelSecretKeys[k] {
			continue
		}
		clean[k] = v
	}
	ch.Config = clean
	return ch
}

func validateChannelInput(req *store.NotificationChannel) string {
	req.Name = strings.TrimSpace(req.Name)
	req.Type = strings.ToLower(strings.TrimSpace(req.Type))
	if req.Name == "" {
		return "name is required"
	}
	switch req.Type {
	case "discord", "telegram", "resend", "webhook":
		return ""
	default:
		return "type must be discord, telegram, resend, or webhook"
	}
}

func (s *Server) handleListChannels(w http.ResponseWriter, r *http.Request) {
	channels, err := s.store.ListChannels(r.Context(), false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list channels")
		return
	}
	sanitized := make([]store.NotificationChannel, len(channels))
	for i, ch := range channels {
		sanitized[i] = sanitizeChannel(ch)
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": sanitized})
}

func (s *Server) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	var req store.NotificationChannel
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if msg := validateChannelInput(&req); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	created, err := s.store.CreateChannel(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create channel")
		return
	}
	writeJSON(w, http.StatusCreated, sanitizeChannel(created))
}

func (s *Server) handleUpdateChannel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req store.NotificationChannel
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	req.ID = id
	if msg := validateChannelInput(&req); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	existing, err := s.store.GetChannel(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "channel not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load channel")
		return
	}

	if req.Config == nil {
		req.Config = map[string]any{}
	}
	// Preserve existing saved secrets when omitted or left blank on update.
	if existing.Type == req.Type {
		for k := range channelSecretKeys {
			raw, ok := req.Config[k]
			empty := !ok || raw == nil
			if !empty {
				if str, isStr := raw.(string); isStr && strings.TrimSpace(str) == "" {
					empty = true
				}
			}
			if empty {
				if prev, hasPrev := existing.Config[k]; hasPrev {
					req.Config[k] = prev
				} else {
					delete(req.Config, k)
				}
			}
		}
	}

	updated, err := s.store.UpdateChannel(r.Context(), req)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "channel not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update channel")
		return
	}
	writeJSON(w, http.StatusOK, sanitizeChannel(updated))
}

func (s *Server) handleDeleteChannel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.DeleteChannel(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "channel not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete channel")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTestChannel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ch, err := s.store.GetChannel(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "channel not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load channel")
		return
	}
	if s.dispatcher == nil {
		writeError(w, http.StatusServiceUnavailable, "notifier unavailable")
		return
	}

	ev := notifier.Event{
		Type:        notifier.EventTest,
		MonitorID:   "test",
		MonitorName: "PingLantern Test",
		URL:         "https://example.com",
		Message:     "This is a test notification from PingLantern.",
		Timestamp:   time.Now().UTC(),
	}
	if err := s.dispatcher.SendToChannel(r.Context(), ch, ev); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": true})
}

func (s *Server) handleRunBackup(w http.ResponseWriter, r *http.Request) {
	if s.backup == nil {
		writeError(w, http.StatusBadRequest, "S3/R2 backup is not enabled")
		return
	}
	key, err := s.backup.RunOnce(r.Context())
	if err != nil {
		s.logger.Error("manual backup failed", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": key})
}
