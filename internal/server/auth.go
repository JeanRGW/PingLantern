package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const sessionCookieName = "pinglantern_session"

func (s *Server) isAuthenticated(r *http.Request) bool {
	// Fail closed if no credentials are configured.
	if s.cfg.AdminPassword == "" && s.cfg.APIToken == "" {
		return false
	}

	// 1. Check Authorization: Bearer <token> (API token only)
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		token := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if s.cfg.APIToken != "" && constantTimeEquals(token, s.cfg.APIToken) {
			return true
		}
	}

	// 2. Check signed HttpOnly session cookie (only valid when password auth is enabled)
	if s.cfg.AdminPassword == "" || len(s.cfg.SessionSecret) == 0 {
		return false
	}
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return false
	}
	return s.verifySessionToken(cookie.Value)
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isAuthenticated(r) {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r)
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.loginLimiter != nil {
		if allowed, retryAfter := s.loginLimiter.Allow(clientIP(r, s.cfg.TrustedProxies)); !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
			writeError(w, http.StatusTooManyRequests, "too many login attempts, please try again later")
			return
		}
	}

	if s.cfg.AdminPassword == "" || len(s.cfg.SessionSecret) == 0 {
		writeError(w, http.StatusUnauthorized, "password login is disabled")
		return
	}

	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if !constantTimeEquals(body.Password, s.cfg.AdminPassword) {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	exp := time.Now().UTC().Add(7 * 24 * time.Hour)
	token := s.signSessionToken(exp)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  exp,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
	})
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": s.isAuthenticated(r),
		"auth_required": true,
	})
}

func (s *Server) signSessionToken(exp time.Time) string {
	payload := fmt.Sprintf("admin.%d", exp.Unix())
	mac := hmac.New(sha256.New, s.cfg.SessionSecret)
	mac.Write([]byte(payload))
	sig := hex.EncodeToString(mac.Sum(nil))
	return payload + "." + sig
}

func (s *Server) verifySessionToken(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != "admin" {
		return false
	}
	expUnix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || time.Now().UTC().Unix() > expUnix {
		return false
	}
	payload := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, s.cfg.SessionSecret)
	mac.Write([]byte(payload))
	expected := hex.EncodeToString(mac.Sum(nil))
	return constantTimeEquals(parts[2], expected)
}

func constantTimeEquals(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
