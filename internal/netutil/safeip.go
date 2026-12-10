package netutil

import (
	"context"
	"fmt"
	"net"
)

var (
	_, cgnatCIDR, _   = net.ParseCIDR("100.64.0.0/10")
	_, thisNetCIDR, _ = net.ParseCIDR("0.0.0.0/8")
)

// IsBlockedIP reports whether ip belongs to loopback, private, link-local,
// CGNAT (100.64.0.0/10), 0.0.0.0/8, multicast, or unspecified ranges.
func IsBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		if cgnatCIDR.Contains(ip4) || thisNetCIDR.Contains(ip4) {
			return true
		}
	}
	return false
}

// ResolveSafeIP resolves host and blocks private/reserved IPs unless allowPrivateIPs is true.
func ResolveSafeIP(ctx context.Context, host string, allowPrivateIPs bool) (net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		if !allowPrivateIPs && IsBlockedIP(ip) {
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
		if !allowPrivateIPs && IsBlockedIP(ipAddr.IP) {
			return nil, fmt.Errorf("blocked private/loopback IP %s for host %s", ipAddr.IP.String(), host)
		}
	}
	return ips[0].IP, nil
}
