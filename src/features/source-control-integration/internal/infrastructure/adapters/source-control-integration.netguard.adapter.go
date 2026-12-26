/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL NETWORK GUARD AND SAFE HTTP CLIENT (V.3 role 11, SEC-SSRF, H-86)

 1. Role:
    - NetworkGuard resolves a provider host and refuses blocked addresses; SafeClient is the single outbound HTTP client factory, injected into every provider adapter.
 2. Invariants:
    - The dialer re-checks the actual connection address, so a DNS answer that changes after registration (rebinding) is refused at call time.
    - Redirects are blocked outright; there is no proxy and no TLS verification bypass. A per-connection CA bundle only adds roots.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"syscall"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
)

type IPResolver interface {
	LookupIP(ctx context.Context, host string) ([]net.IP, error)
}

type systemResolver struct{}

func (systemResolver) LookupIP(ctx context.Context, host string) ([]net.IP, error) {
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	out := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		out = append(out, addr.IP)
	}
	return out, err
}

type NetworkGuard struct {
	resolver      IPResolver
	allowLoopback bool
}

func NewNetworkGuard(resolver IPResolver, allowLoopback bool) *NetworkGuard {
	if resolver == nil {
		resolver = systemResolver{}
	}
	return &NetworkGuard{resolver: resolver, allowLoopback: allowLoopback}
}

func (g *NetworkGuard) Check(ctx context.Context, rawURL string, allowedHosts []string) error {
	parsed, err := rules.ValidateBaseURL(rawURL, rules.URLPolicy{AllowedHosts: allowedHosts, AllowInsecureLoopback: g.allowLoopback})
	if err != nil {
		return err
	}
	if net.ParseIP(parsed.Hostname()) != nil {
		return nil
	}
	ips, err := instrument.ClientSpanResult(ctx, contracts.SpanDNSLookup, func(ctx context.Context) ([]net.IP, error) {
		ips, err := g.resolver.LookupIP(ctx, parsed.Hostname())
		if err == nil && len(ips) > 0 {
			return ips, nil
		}
		return nil, instrument.Originate(contracts.ErrorType(contracts.ErrProviderUnavailable), errors.Join(contracts.ErrProviderUnavailable, err))
	})
	if err != nil {
		return err
	}
	for _, ip := range ips {
		if rules.IsBlockedIP(ip, g.allowLoopback) {
			return contracts.ErrHostNotAllowed
		}
	}
	return nil
}

type SafeClient struct {
	allowLoopback bool
	timeout       contracts.Span
}

func NewSafeClient(allowLoopback bool, timeout contracts.Span) *SafeClient {
	return &SafeClient{allowLoopback: allowLoopback, timeout: timeout}
}

func (c *SafeClient) dialControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil || rules.IsBlockedIP(net.ParseIP(host), c.allowLoopback) {
		return contracts.ErrHostNotAllowed
	}
	return nil
}

func (c *SafeClient) For(caPEM contracts.Credential) (Doer, error) {
	dialer := &net.Dialer{Control: c.dialControl}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if !caPEM.Empty() {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(caPEM.Reveal())) {
			return nil, contracts.ErrInvalid
		}
		tlsCfg.RootCAs = pool
	}
	transport := &http.Transport{DialContext: dialer.DialContext, TLSClientConfig: tlsCfg, Proxy: nil}
	return resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: c.timeout, BlockRedirects: true, Transport: transport}), nil
}

type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

type ClientFactory interface {
	For(caPEM contracts.Credential) (Doer, error)
}
