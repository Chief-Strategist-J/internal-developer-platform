/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GUARDED OUTBOUND HTTP CLIENT (I-84, I-146)

 1. Role:
    - HTTP client for URLs a user supplies: redirects blocked, and private, loopback, link-local and CGNAT addresses refused at dial time.
 2. Invariants:
    - The check runs on the resolved IP, so a public name pointing at a private address is refused. No proxy.
*/
package resilience

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"syscall"
	"time"
)

var ErrBlockedAddress = errors.New("target address is not allowed")

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

func NewGuardedHTTPClient(timeout time.Duration, allowedPrivateCIDRs []string) *http.Client {
	transport := &http.Transport{DialContext: NewGuardedDialer(allowedPrivateCIDRs).DialContext, DisableKeepAlives: true}
	return NewHTTPClient(HTTPClientConfig{Timeout: timeout, BlockRedirects: true, Transport: transport})
}

func NewGuardedDialer(allowedPrivateCIDRs []string) *net.Dialer {
	allowed := make([]netip.Prefix, 0, len(allowedPrivateCIDRs))
	for _, raw := range allowedPrivateCIDRs {
		if p, err := netip.ParsePrefix(raw); err == nil {
			allowed = append(allowed, p)
		}
	}
	return &net.Dialer{Control: func(_, address string, _ syscall.RawConn) error { return guardAddress(address, allowed) }}
}

func guardAddress(address string, allowed []netip.Prefix) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return ErrBlockedAddress
	}
	ip := ap.Addr().Unmap()
	if slices.ContainsFunc(allowed, func(p netip.Prefix) bool { return p.Contains(ip) }) {
		return nil
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || cgnatPrefix.Contains(ip) {
		return ErrBlockedAddress
	}
	return nil
}
