/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SAFE GO-GIT HTTP TRANSPORT (SEC-SSRF, I-146)

 1. Role:
    - Installs SSRF-pinned HTTP/HTTPS protocol clients for go-git/v5 with redirect blocking and dial-time IP validation.
 2. Invariants:
    - Never follows cross-host redirects; rejects private, link-local, CGNAT, and unapproved loopback IPs at TCP dial time. Zero inline comments below this header.
*/
package gitexec

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"syscall"
	"time"

	"github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
)

const defaultTransportTimeout = 60 * time.Second

type allowLoopbackKey struct{}

var installOnce sync.Once

func withLoopbackPolicy(ctx context.Context, allow bool) context.Context {
	return context.WithValue(ctx, allowLoopbackKey{}, allow)
}

func loopbackFrom(ctx context.Context) bool {
	v, _ := ctx.Value(allowLoopbackKey{}).(bool)
	return v
}

func installSafeTransport() {
	installOnce.Do(func() {
		httpClient := resilience.NewHTTPClient(resilience.HTTPClientConfig{
			Timeout:        defaultTransportTimeout,
			BlockRedirects: true,
			Transport:      &policyRoundTripper{},
		})
		tr := githttp.NewClient(httpClient)
		client.InstallProtocol("https", tr)
		client.InstallProtocol("http", tr)
	})
}

type policyRoundTripper struct{}

func (p *policyRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	instrument.InjectHTTPHeaders(req.Context(), req.Header)
	allow := loopbackFrom(req.Context())
	dialer := &net.Dialer{
		Timeout: defaultTransportTimeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return ErrHostBlocked
			}
			addr, err := netip.ParseAddr(host)
			if err != nil || isBlockedAddr(addr.Unmap(), allow) {
				return ErrHostBlocked
			}
			return nil
		},
	}
	tr := &http.Transport{
		DialContext:     dialer.DialContext,
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		Proxy:           nil,
	}
	defer tr.CloseIdleConnections()
	return tr.RoundTrip(req)
}
