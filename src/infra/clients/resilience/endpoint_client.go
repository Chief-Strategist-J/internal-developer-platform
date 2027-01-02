/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT ENDPOINT CLIENT (I-56, I-84)

  - For a server address a tenant typed: https may reach public addresses, plain http only a listed private range.
  - The resolved IP is checked at dial time, redirects are blocked and no proxy is used.
*/
package resilience

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"syscall"
	"time"
)

type byScheme struct{ secure, plain http.RoundTripper }

func (t byScheme) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme == "https" {
		return t.secure.RoundTrip(r)
	}
	return t.plain.RoundTrip(r)
}

func listedPrefixes(cidrs []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, raw := range cidrs {
		if p, err := netip.ParsePrefix(raw); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func listed(ip netip.Addr, allowed []netip.Prefix) bool {
	return slices.ContainsFunc(allowed, func(p netip.Prefix) bool { return p.Contains(ip.Unmap()) })
}

func NewEndpointHTTPClient(timeout time.Duration, allowedPrivateCIDRs []string) *http.Client {
	allowed := listedPrefixes(allowedPrivateCIDRs)
	private := &net.Dialer{Control: func(_, address string, _ syscall.RawConn) error {
		if ap, err := netip.ParseAddrPort(address); err == nil && listed(ap.Addr(), allowed) {
			return nil
		}
		return ErrBlockedAddress
	}}
	transport := byScheme{
		secure: &http.Transport{DialContext: NewGuardedDialer(allowedPrivateCIDRs).DialContext, DisableKeepAlives: true},
		plain:  &http.Transport{DialContext: private.DialContext, DisableKeepAlives: true},
	}
	return NewHTTPClient(HTTPClientConfig{Timeout: timeout, BlockRedirects: true, Transport: transport})
}

// CheckEndpoint applies the dial rules when an address is saved, so a refused address is reported then.
func CheckEndpoint(ctx context.Context, raw string, allowedPrivateCIDRs []string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ErrBlockedAddress
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", u.Hostname())
	if err != nil || len(ips) == 0 {
		return ErrBlockedAddress
	}
	allowed := listedPrefixes(allowedPrivateCIDRs)
	for _, ip := range ips {
		if listed(ip, allowed) {
			continue
		}
		port := u.Port()
		if port == "" {
			port = "443"
		}
		if u.Scheme != "https" || guardAddress(net.JoinHostPort(ip.Unmap().String(), port), nil) != nil {
			return ErrBlockedAddress
		}
	}
	return nil
}
