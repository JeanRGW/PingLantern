package server

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type ipRateLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	hits      map[string][]time.Time
	lastClean time.Time
}

func newIPRateLimiter(limit int, window time.Duration) *ipRateLimiter {
	return &ipRateLimiter{
		limit:     limit,
		window:    window,
		hits:      make(map[string][]time.Time),
		lastClean: time.Now(),
	}
}

func (l *ipRateLimiter) Allow(ip string) (bool, time.Duration) {
	now := time.Now()
	cutoff := now.Add(-l.window)

	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastClean) >= l.window || len(l.hits) > 1000 {
		for k, times := range l.hits {
			kept := pruneOld(times, cutoff)
			if len(kept) == 0 {
				delete(l.hits, k)
			} else {
				l.hits[k] = kept
			}
		}
		l.lastClean = now
	}

	recent := pruneOld(l.hits[ip], cutoff)
	if len(recent) >= l.limit {
		l.hits[ip] = recent
		retry := recent[0].Add(l.window).Sub(now)
		if retry < time.Second {
			retry = time.Second
		}
		return false, retry
	}

	l.hits[ip] = append(recent, now)
	return true, 0
}

func pruneOld(times []time.Time, cutoff time.Time) []time.Time {
	idx := 0
	for idx < len(times) && !times[idx].After(cutoff) {
		idx++
	}
	if idx == 0 {
		return times
	}
	return append([]time.Time(nil), times[idx:]...)
}

// clientIP returns the real client IP. X-Forwarded-For is only honored when the
// direct peer is a trusted proxy; the header is then walked right-to-left and the
// first entry that is not itself a trusted proxy wins (so clients cannot spoof it
// by prepending fake entries).
func clientIP(r *http.Request, trusted []*net.IPNet) string {
	peer := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		peer = h
	}
	peerIP := net.ParseIP(peer)
	if peerIP == nil || !ipInNets(peerIP, trusted) {
		return peer
	}

	var entries []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		entries = append(entries, strings.Split(v, ",")...)
	}
	for i := len(entries) - 1; i >= 0; i-- {
		ip := net.ParseIP(strings.TrimSpace(entries[i]))
		if ip == nil {
			// Malformed entry: stop trusting anything further left.
			break
		}
		if !ipInNets(ip, trusted) {
			return ip.String()
		}
	}
	return peer
}

func ipInNets(ip net.IP, nets []*net.IPNet) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
