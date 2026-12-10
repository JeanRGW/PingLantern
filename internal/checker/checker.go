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
	"os/exec"
	"strconv"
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

// Prober performs HTTP(S), TCP (IP:port), and ICMP Ping (IP/host) checks.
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

// NormalizeMonitorType normalizes a monitor type, defaulting to http.
func NormalizeMonitorType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case store.MonitorTypeTCP:
		return store.MonitorTypeTCP
	case store.MonitorTypePing:
		return store.MonitorTypePing
	default:
		return store.MonitorTypeHTTP
	}
}

// ValidateTargetURL checks an HTTP(S) target URL.
func ValidateTargetURL(raw string) error {
	return ValidateTarget(store.MonitorTypeHTTP, raw)
}

// ValidateTarget validates target syntax for http, tcp (IP:port / host:port), or ping (IP / host).
func ValidateTarget(monitorType, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("target is required")
	}

	switch NormalizeMonitorType(monitorType) {
	case store.MonitorTypeHTTP:
		u, err := url.Parse(raw)
		if err != nil {
			return fmt.Errorf("invalid url: %w", err)
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return fmt.Errorf("unsupported url scheme %q (only http and https allowed)", u.Scheme)
		}
		if u.Hostname() == "" {
			return errors.New("url hostname or IP is required")
		}
		return nil

	case store.MonitorTypeTCP:
		cleaned := strings.TrimPrefix(raw, "tcp://")
		host, portStr, err := net.SplitHostPort(cleaned)
		if err != nil {
			return errors.New("TCP target must be in host:port or ip:port format (e.g. 1.1.1.1:443)")
		}
		if strings.TrimSpace(host) == "" {
			return errors.New("TCP host or IP is required")
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("invalid TCP port %q (must be 1-65535)", portStr)
		}
		return nil

	case store.MonitorTypePing:
		cleaned := strings.TrimPrefix(raw, "ping://")
		cleaned = strings.TrimPrefix(cleaned, "icmp://")
		if strings.ContainsAny(cleaned, " \t\n\r/\\;|&$`") {
			return errors.New("ping target must be a bare IP address or hostname (e.g. 1.1.1.1 or example.com)")
		}
		if net.ParseIP(cleaned) != nil {
			return nil
		}
		// Reject host:port for bare ping
		if _, _, err := net.SplitHostPort(cleaned); err == nil {
			return errors.New("ping target should not include a port (use TCP mode for ip:port)")
		}
		return nil

	default:
		return fmt.Errorf("unsupported monitor type %q", monitorType)
	}
}

// Probe executes a single HTTP(S), TCP, or ICMP Ping check against a Monitor.
func (p *Prober) Probe(ctx context.Context, m store.Monitor) ProbeResult {
	switch NormalizeMonitorType(m.Type) {
	case store.MonitorTypeTCP:
		return p.probeTCP(ctx, m)
	case store.MonitorTypePing:
		return p.probePing(ctx, m)
	default:
		return p.probeHTTP(ctx, m)
	}
}

func (p *Prober) probeTCP(ctx context.Context, m store.Monitor) ProbeResult {
	res := ProbeResult{CheckedAt: time.Now().UTC()}
	if err := ValidateTarget(store.MonitorTypeTCP, m.URL); err != nil {
		res.ErrorMessage = err.Error()
		return res
	}

	timeout := time.Duration(m.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cleaned := strings.TrimPrefix(strings.TrimSpace(m.URL), "tcp://")
	host, port, _ := net.SplitHostPort(cleaned)

	dnsStart := time.Now()
	ip, err := p.resolveSafeIP(probeCtx, host)
	res.DNSMs = time.Since(dnsStart).Milliseconds()
	if err != nil {
		res.ErrorMessage = err.Error()
		return res
	}

	start := time.Now()
	dialer := &net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(probeCtx, "tcp", net.JoinHostPort(ip.String(), port))
	res.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		res.ErrorMessage = err.Error()
		return res
	}
	_ = conn.Close()
	res.Up = true
	return res
}

func (p *Prober) probePing(ctx context.Context, m store.Monitor) ProbeResult {
	res := ProbeResult{CheckedAt: time.Now().UTC()}
	if err := ValidateTarget(store.MonitorTypePing, m.URL); err != nil {
		res.ErrorMessage = err.Error()
		return res
	}

	timeout := time.Duration(m.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout+2*time.Second)
	defer cancel()

	host := strings.TrimSpace(m.URL)
	host = strings.TrimPrefix(host, "ping://")
	host = strings.TrimPrefix(host, "icmp://")

	dnsStart := time.Now()
	ip, err := p.resolveSafeIP(probeCtx, host)
	res.DNSMs = time.Since(dnsStart).Milliseconds()
	if err != nil {
		res.ErrorMessage = err.Error()
		return res
	}

	timeoutSec := max(int(math.Ceil(timeout.Seconds())), 1)
	start := time.Now()
	// Pass the resolved IP literal directly (never invokes a shell).
	cmd := exec.CommandContext(probeCtx, "ping", "-c", "1", "-W", strconv.Itoa(timeoutSec), ip.String())
	out, err := cmd.CombinedOutput()
	res.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		} else if lines := strings.Split(msg, "\n"); len(lines) > 0 {
			msg = strings.TrimSpace(lines[len(lines)-1])
		}
		res.ErrorMessage = fmt.Sprintf("icmp ping failed: %s", msg)
		return res
	}

	res.Up = true
	return res
}

func (p *Prober) probeHTTP(ctx context.Context, m store.Monitor) ProbeResult {
	res := ProbeResult{CheckedAt: time.Now().UTC()}

	if err := ValidateTarget(store.MonitorTypeHTTP, m.URL); err != nil {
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
			ip, err := p.resolveSafeIP(dctx, host)
			if err != nil {
				return nil, err
			}
			return dialer.DialContext(dctx, network, net.JoinHostPort(ip.String(), port))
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

func (p *Prober) resolveSafeIP(ctx context.Context, host string) (net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		if !p.AllowPrivateIPs && isBlockedIP(ip) {
			return nil, fmt.Errorf("blocked private/loopback IP %s", ip.String())
		}
		return ip, nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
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
	return ips[0].IP, nil
}

func isBlockedIP(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified()
}
