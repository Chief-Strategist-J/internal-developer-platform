/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITHUB SAFE HTTP CLIENT (I-56, I-146, I-147, I-157)

 1. Role:
    - Bounded, rate-limited, SSRF-pinned GitHub REST client built on resilience.NewHTTPClient.
 2. Invariants:
    - Blocks cross-host redirects (I-146), caps response body bytes (I-147), pins dial IPs (I-56), and throttles outbound requests (I-157).
    - Zero inline comments below this header.
*/
package github

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/time/rate"

	"internal-developer-platform/src/infra/clients/resilience"
)

const (
	defaultTimeout     = 15 * time.Second
	defaultMaxBytes    = 4 * 1024 * 1024
	defaultRPS         = 20
	defaultRetryMax    = 3
	defaultBaseBackoff = 200 * time.Millisecond
	defaultMaxBackoff  = 5 * time.Second
	defaultMaxAfter    = 15 * time.Second
	githubAPIVersion   = "2022-11-28"
	githubAcceptHeader = "application/vnd.github+json"
	cgnatCIDR          = "100.64.0.0/10"
)

type Client struct {
	cfg     Config
	limiter *rate.Limiter
}

func NewClient(cfg Config) *Client {
	cfg = normalizeConfig(cfg)
	return &Client{cfg: cfg, limiter: rate.NewLimiter(rate.Limit(cfg.RequestsPerSecond), cfg.RequestsPerSecond)}
}

func normalizeConfig(cfg Config) Config {
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	if cfg.MaxResponseBytes <= 0 {
		cfg.MaxResponseBytes = defaultMaxBytes
	}
	if cfg.RequestsPerSecond <= 0 {
		cfg.RequestsPerSecond = defaultRPS
	}
	if cfg.RetryMaxAttempts <= 0 {
		cfg.RetryMaxAttempts = defaultRetryMax
	}
	if cfg.RetryBaseBackoff <= 0 {
		cfg.RetryBaseBackoff = defaultBaseBackoff
	}
	if cfg.RetryMaxBackoff <= 0 {
		cfg.RetryMaxBackoff = defaultMaxBackoff
	}
	if cfg.MaxRetryAfter <= 0 {
		cfg.MaxRetryAfter = defaultMaxAfter
	}
	return cfg
}

func (c *Client) httpClient(caPEM string) (*http.Client, error) {
	dialer := &net.Dialer{Control: c.dialControl}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if strings.TrimSpace(caPEM) != "" {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(caPEM)) {
			return nil, &APIError{StatusCode: http.StatusBadRequest, Kind: ErrKindInvalid}
		}
		tlsCfg.RootCAs = pool
	}
	transport := &http.Transport{DialContext: dialer.DialContext, TLSClientConfig: tlsCfg, Proxy: nil}
	return resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: c.cfg.Timeout, BlockRedirects: true, Transport: transport}), nil
}

func (c *Client) dialControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return &APIError{StatusCode: http.StatusForbidden, Kind: ErrKindHostBlocked}
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || isBlockedAddr(addr, c.cfg.AllowInsecureLoopback) {
		return &APIError{StatusCode: http.StatusForbidden, Kind: ErrKindHostBlocked}
	}
	return nil
}

func isBlockedAddr(addr netip.Addr, allowLoopback bool) bool {
	addr = addr.Unmap()
	if addr.IsLoopback() {
		return !allowLoopback
	}
	cgnat := netip.MustParsePrefix(cgnatCIDR)
	return !addr.IsValid() || addr.IsPrivate() || addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() || cgnat.Contains(addr)
}

func (c *Client) validateURL(raw string, allowedHosts []string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
		return &APIError{StatusCode: http.StatusForbidden, Kind: ErrKindHostBlocked}
	}
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && c.cfg.AllowInsecureLoopback) {
		return &APIError{StatusCode: http.StatusForbidden, Kind: ErrKindHostBlocked}
	}
	if len(allowedHosts) > 0 && !slices.ContainsFunc(allowedHosts, func(h string) bool { return strings.EqualFold(strings.TrimSpace(h), parsed.Hostname()) }) {
		return &APIError{StatusCode: http.StatusForbidden, Kind: ErrKindHostBlocked}
	}
	if addr, perr := netip.ParseAddr(parsed.Hostname()); perr == nil && isBlockedAddr(addr, c.cfg.AllowInsecureLoopback) {
		return &APIError{StatusCode: http.StatusForbidden, Kind: ErrKindHostBlocked}
	}
	return nil
}

type rawCall struct {
	opts   RequestOptions
	method string
	path   string
	query  url.Values
	body   []byte
}

type rawReply struct {
	status int
	body   []byte
	header http.Header
}

func (c *Client) doRaw(ctx context.Context, rc rawCall) (rawReply, error) {
	hc, err := c.httpClient(rc.opts.CAPEM)
	if err != nil {
		return rawReply{}, err
	}
	var last rawReply
	for attempt := 0; attempt < c.cfg.RetryMaxAttempts; attempt++ {
		out, callErr := c.attemptRaw(ctx, hc, rc)
		if callErr == nil {
			callErr = classifyReply(out, rc.method)
		}
		if callErr == nil || !shouldRetry(callErr, rc.method) {
			return out, callErr
		}
		last = out
		if attempt+1 < c.cfg.RetryMaxAttempts && waitBackoff(ctx, attempt, callErr, c.cfg) != nil {
			return out, &APIError{StatusCode: http.StatusServiceUnavailable, Kind: ErrKindUnavailable}
		}
	}
	return last, &APIError{StatusCode: last.status, Kind: ErrKindUnavailable}
}

func (c *Client) attemptRaw(ctx context.Context, hc *http.Client, rc rawCall) (rawReply, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return rawReply{}, &APIError{StatusCode: http.StatusServiceUnavailable, Kind: ErrKindUnavailable}
	}
	req, err := c.buildRequest(ctx, rc)
	if err != nil {
		return rawReply{}, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return rawReply{}, mapTransportErr(err, rc.method)
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, int64(c.cfg.MaxResponseBytes)+1))
	if readErr != nil {
		return rawReply{}, mapTransportErr(readErr, rc.method)
	}
	if len(raw) > c.cfg.MaxResponseBytes {
		return rawReply{}, &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindTooLarge}
	}
	return rawReply{status: resp.StatusCode, body: raw, header: resp.Header}, nil
}

func (c *Client) buildRequest(ctx context.Context, rc rawCall) (*http.Request, error) {
	full := strings.TrimRight(rc.opts.BaseURL, "/") + rc.path
	if err := c.validateURL(full, rc.opts.AllowedHosts); err != nil {
		return nil, err
	}
	var reader io.Reader
	if len(rc.body) > 0 {
		reader = bytes.NewReader(rc.body)
	}
	req, err := http.NewRequestWithContext(ctx, rc.method, full, reader)
	if err != nil {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Kind: ErrKindInvalid}
	}
	if len(rc.query) > 0 {
		req.URL.RawQuery = rc.query.Encode()
	}
	applyHeaders(req, rc)
	return req, nil
}

func applyHeaders(req *http.Request, rc rawCall) {
	req.Header.Set("Accept", githubAcceptHeader)
	req.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	if len(rc.body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if rc.opts.Token != "" {
		req.Header.Set("Authorization", "Bearer "+rc.opts.Token)
	}
	for k, v := range rc.opts.Headers {
		req.Header.Set(k, v)
	}
}

func mapTransportErr(err error, method string) error {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	if isIdempotent(method) {
		return &APIError{StatusCode: http.StatusServiceUnavailable, Kind: ErrKindUnavailable}
	}
	return &APIError{StatusCode: http.StatusServiceUnavailable, Kind: ErrKindUnknown, UnknownOutcome: true}
}

func isIdempotent(method string) bool {
	return method == http.MethodGet || method == http.MethodPut || method == http.MethodDelete || method == http.MethodHead
}

func classifyReply(r rawReply, method string) error {
	if r.status == http.StatusTooManyRequests || (r.status == http.StatusForbidden && (r.header.Get("Retry-After") != "" || r.header.Get("X-RateLimit-Remaining") == "0")) {
		return &APIError{StatusCode: r.status, Kind: ErrKindThrottled, RetryAfter: parseRetryAfter(r.header.Get("Retry-After"))}
	}
	switch {
	case r.status == http.StatusUnauthorized || r.status == http.StatusForbidden:
		return &APIError{StatusCode: r.status, Kind: ErrKindCredential}
	case r.status == http.StatusNotFound:
		return &APIError{StatusCode: r.status, Kind: ErrKindNotFound}
	case r.status == http.StatusConflict || r.status == http.StatusUnprocessableEntity:
		return &APIError{StatusCode: r.status, Kind: ErrKindConflict}
	case r.status >= http.StatusInternalServerError && isIdempotent(method):
		return &APIError{StatusCode: r.status, Kind: ErrKindUnavailable}
	case r.status >= http.StatusInternalServerError:
		return &APIError{StatusCode: r.status, Kind: ErrKindUnknown, UnknownOutcome: true}
	case r.status >= http.StatusBadRequest:
		return &APIError{StatusCode: r.status, Kind: ErrKindInvalid}
	}
	return nil
}

func parseRetryAfter(raw string) time.Duration {
	if sec, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && sec > 0 {
		return time.Duration(sec) * time.Second
	}
	return 0
}

func shouldRetry(err error, method string) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	if apiErr.Kind == ErrKindThrottled {
		return true
	}
	return isIdempotent(method) && apiErr.Kind == ErrKindUnavailable
}

func waitBackoff(ctx context.Context, attempt int, err error, cfg Config) error {
	delay := cfg.RetryBaseBackoff << attempt
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.RetryAfter > 0 {
		delay = min(apiErr.RetryAfter, cfg.MaxRetryAfter)
	}
	delay = min(delay, cfg.RetryMaxBackoff)
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func decodeJSON[T any](raw []byte) (T, error) {
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindUnavailable}
	}
	return out, nil
}
