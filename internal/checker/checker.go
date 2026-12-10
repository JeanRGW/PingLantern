package checker

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"time"

	"github.com/JeanRGW/PingLantern/internal/store"
)

const maxBodyBytes = 1 << 20 // 1 MiB cap when inspecting keyword

// ProbeResult captures the detailed timing, HTTP status, and TLS certificate info of a single probe.
type ProbeResult struct {
	Up           bool
	StatusCode   int
	LatencyMs    int64
	DNSMs        int64
	TLSMs        int64
	TTFBMs       int64
	ErrorMessage string
	SSLExpiresAt *time.Time
	SSLIssuer    string
	SSLDaysLeft  *int
	CheckedAt    time.Time
}

// Prober performs HTTP(S) and TLS checks.
type Prober struct {
	AllowPrivateIPs bool
	UserAgent       string
}

// NewProber creates a Prober with safe defaults.
func NewProber(allowPrivateIPs bool) *Prober {
	return &Prober{
		AllowPrivateIPs: allowPrivateIPs,
		UserAgent:       "PingLantern/1.0 (+https://github.com/JeanRGW/PingLantern)",
	}
}

// ValidateTargetURL checks scheme and basic syntax.
func ValidateTargetURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("unsupported url scheme %q (only http and https allowed)", u.Scheme)
	}
	if u.Hostname() == "" {
		return errors.New("url hostname is required")
	}
	return nil
}

// Probe executes a single HTTP(S) and optional SSL certificate check against a Monitor.
func (p *Prober) Probe(ctx context.Context, m store.Monitor) ProbeResult {
	res := ProbeResult{CheckedAt: time.Now().UTC()}

	if err := ValidateTargetURL(m.URL); err != nil {
		res.ErrorMessage = err.Error()
		return res
	}

	timeout := time.Duration(m.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var (
		dnsStart, tlsStart, reqStart time.Time
		dnsDur, tlsDur, ttfbDur      time.Duration
	)

	trace := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { dnsStart = time.Now() },
		DNSDone: func(httptrace.DNSDoneInfo) {
			if !dnsStart.IsZero() {
				dnsDur = time.Since(dnsStart)
			}
		},
		TLSHandshakeStart: func() { tlsStart = time.Now() },
		TLSHandshakeDone: func(tls.ConnectionState, error) {
			if !tlsStart.IsZero() {
				tlsDur = time.Since(tlsStart)
			}
		},
		GotFirstResponseByte: func() {
			if !reqStart.IsZero() {
				ttfbDur = time.Since(reqStart)
			}
		},
	}

	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 0}
	transport := &http.Transport{
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		DialContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(dctx, host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, fmt.Errorf("no IP addresses found for %s", host)
			}
			for _, ipAddr := range ips {
				if !p.AllowPrivateIPs && isBlockedIP(ipAddr.IP) {
					return nil, fmt.Errorf("blocked private/loopback IP %s for host %s", ipAddr.IP.String(), host)
				}
			}
			return dialer.DialContext(dctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}
	defer transport.CloseIdleConnections()

	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}
	if !m.FollowRedirects {
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}

	method := strings.ToUpper(strings.TrimSpace(m.Method))
	if method == "" {
		method = http.MethodGet
	}

	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(probeCtx, trace), method, m.URL, nil)
	if err != nil {
		res.ErrorMessage = err.Error()
		return res
	}
	req.Header.Set("User-Agent", p.UserAgent)
	for k, v := range m.Headers {
		if strings.TrimSpace(k) != "" {
			req.Header.Set(k, v)
		}
	}

	reqStart = time.Now()
	resp, err := client.Do(req)
	totalDur := time.Since(reqStart)

	res.LatencyMs = totalDur.Milliseconds()
	res.DNSMs = dnsDur.Milliseconds()
	res.TLSMs = tlsDur.Milliseconds()
	res.TTFBMs = ttfbDur.Milliseconds()

	if err != nil {
		res.ErrorMessage = err.Error()
		return res
	}
	defer resp.Body.Close()

	res.StatusCode = resp.StatusCode

	// Inspect TLS leaf certificate when HTTPS is used.
	if m.CheckSSL && resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		cert := resp.TLS.PeerCertificates[0]
		exp := cert.NotAfter.UTC()
		res.SSLExpiresAt = &exp
		res.SSLIssuer = cert.Issuer.CommonName
		if res.SSLIssuer == "" && len(cert.Issuer.Organization) > 0 {
			res.SSLIssuer = cert.Issuer.Organization[0]
		}
		daysLeft := int(math.Floor(time.Until(exp).Hours() / 24.0))
		res.SSLDaysLeft = &daysLeft
	}

	// Read body if keyword assertion is configured, otherwise drain a small amount.
	if m.Keyword != "" {
		bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
		if readErr != nil {
			res.ErrorMessage = fmt.Sprintf("read body: %v", readErr)
			return res
		}
		if !strings.Contains(string(bodyBytes), m.Keyword) {
			res.ErrorMessage = fmt.Sprintf("keyword %q not found in response body", m.Keyword)
			return res
		}
	} else {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	}

	// Validate HTTP status code.
	expected := m.ExpectedStatus
	if expected > 0 {
		if resp.StatusCode != expected {
			res.ErrorMessage = fmt.Sprintf("unexpected status code %d (expected %d)", resp.StatusCode, expected)
			return res
		}
	} else if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		res.ErrorMessage = fmt.Sprintf("non-2xx status code %d", resp.StatusCode)
		return res
	}

	res.Up = true
	return res
}

func isBlockedIP(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified()
}
