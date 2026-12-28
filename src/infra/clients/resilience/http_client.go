/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SHARED RESILIENT HTTP CLIENT FACTORY (I-04, I-14, I-146)

 1. Role:
    - Centralizes outbound *http.Client construction with bounded timeouts and redirect SSRF controls.
    - Eliminates ad-hoc &http.Client{} instantiations across CLI, bridges, and feature adapters.
    - Sends the W3C trace context of the request's context on every call (OB-50); baggage is never sent.
 2. Invariants:
    - Defaults unset timeouts to 15 seconds.
    - Zero mid-function comments below this header.
*/
package resilience

import (
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	apperrors "internal-developer-platform/src/shared/errors"
)

type HTTPClientConfig struct {
	Timeout            time.Duration
	BlockRedirects     bool
	ReturnLastRedirect bool
	SameHostOnly       string
	MaxRedirects       int
	Transport          http.RoundTripper
	RedirectErrMessage string
}

func returnLastRedirect(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

type tracedTransport struct{ base http.RoundTripper }

func (t tracedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	effect.MarkRequest(req)
	if !trace.SpanContextFromContext(req.Context()).IsValid() {
		return t.base.RoundTrip(req)
	}
	out := req.Clone(req.Context())
	propagation.TraceContext{}.Inject(out.Context(), propagation.HeaderCarrier(out.Header))
	return t.base.RoundTrip(out)
}

func (t tracedTransport) CloseIdleConnections() {
	if closer, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

func traced(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return tracedTransport{base: base}
}

func NewHTTPClient(cfg HTTPClientConfig) *http.Client {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	client := &http.Client{Timeout: timeout, Transport: traced(cfg.Transport)}
	if cfg.ReturnLastRedirect {
		client.CheckRedirect = returnLastRedirect
		return client
	}
	if cfg.SameHostOnly != "" {
		client.CheckRedirect = buildSameHostRedirectCheck(cfg.SameHostOnly, cfg.MaxRedirects)
		return client
	}
	msg := cfg.RedirectErrMessage
	if msg == "" {
		msg = "outbound HTTP redirect blocked per I-146"
	}
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return apperrors.NewDownstreamUnavailableError(msg)
	}
	return client
}

func buildSameHostRedirectCheck(targetHost string, maxHops int) func(*http.Request, []*http.Request) error {
	if maxHops <= 0 {
		maxHops = 3
	}
	return func(req *http.Request, via []*http.Request) error {
		req.Header.Del("Authorization")
		req.Header.Del("Cookie")
		req.Header.Del("X-API-Key")
		if req.URL.Host != targetHost {
			return fmt.Errorf("cross-host redirect blocked from %s to %s", targetHost, req.URL.Host)
		}
		if len(via) >= maxHops {
			return fmt.Errorf("too many redirects")
		}
		return nil
	}
}
