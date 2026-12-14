/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL PROVIDER API CLIENT (V.3 role 11, I-43, H-40, H-31)

 1. Role:
    - One REST caller shared by the provider adapters: host policy, request limiter, response cap, bounded retries and status-to-kind mapping.
 2. Invariants:
    - Retries live only here, inside the configured attempt budget and backoff cap: 429 and idempotent methods on 5xx or transport errors.
    - A non-idempotent call that may have been delivered and failed is an unknown outcome; the caller resolves it by lookup, never by a second write.
    - 401/403 map to the credential kind, 429 to throttled, 5xx to unavailable, an oversized body to unavailable; provider text is never copied into errors.
    - Zero inline comments below this header.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
)

type APIClient struct {
	clients ClientFactory
	cfg     contracts.Config
	limiter *rate.Limiter
}

func NewAPIClient(clients ClientFactory, cfg contracts.Config) *APIClient {
	return &APIClient{clients: clients, cfg: cfg, limiter: rate.NewLimiter(rate.Limit(cfg.RequestsPerSecond), cfg.RequestsPerSecond)}
}

type call struct {
	target  contracts.ProviderTarget
	method  string
	path    string
	query   url.Values
	headers map[string]string
	body    any
	form    url.Values
}

type reply struct {
	status int
	body   []byte
	header http.Header
}

func (r reply) decode(dst any) error {
	if err := json.Unmarshal(r.body, dst); err != nil {
		return contracts.ErrProviderUnavailable
	}
	return nil
}

func idempotentMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodPut || method == http.MethodDelete || method == http.MethodHead
}

func (c *APIClient) request(ctx context.Context, cl call) (*http.Request, error) {
	full := strings.TrimRight(cl.target.BaseURL, "/") + cl.path
	if _, err := rules.ValidateBaseURL(full, rules.URLPolicy{AllowedHosts: cl.target.Hosts, AllowInsecureLoopback: c.cfg.AllowInsecureLoopback}); err != nil {
		return nil, err
	}
	var payload io.Reader
	if cl.form != nil {
		payload = strings.NewReader(cl.form.Encode())
	} else if cl.body != nil {
		raw, err := json.Marshal(cl.body)
		if err != nil {
			return nil, contracts.ErrInvalid
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, cl.method, full, payload)
	if err != nil {
		return nil, contracts.ErrInvalid
	}
	req.URL.RawQuery = cl.query.Encode()
	return req, nil
}

func (c *APIClient) headers(req *http.Request, cl call) {
	req.Header.Set("Accept", "application/json")
	if cl.form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else if cl.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range cl.headers {
		req.Header.Set(key, value)
	}
}

func (c *APIClient) once(ctx context.Context, doer Doer, cl call) (reply, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return reply{}, contracts.ErrProviderUnavailable
	}
	req, err := c.request(ctx, cl)
	if err != nil {
		return reply{}, err
	}
	c.headers(req, cl)
	resp, err := doer.Do(req)
	if err != nil {
		return reply{}, transportError(err, cl.method)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(c.cfg.MaxResponseBytes)+1))
	if err != nil {
		return reply{}, transportError(err, cl.method)
	}
	if len(body) > c.cfg.MaxResponseBytes {
		return reply{}, contracts.ErrResponseTooLarge
	}
	return reply{status: resp.StatusCode, body: body, header: resp.Header}, nil
}

func transportError(err error, method string) error {
	if errors.Is(err, contracts.ErrHostNotAllowed) {
		return contracts.ErrHostNotAllowed
	}
	if idempotentMethod(method) {
		return contracts.ErrProviderUnavailable
	}
	return contracts.ErrOutcomeUnknown
}

func (c *APIClient) throttled(r reply) bool {
	if r.status == http.StatusTooManyRequests {
		return true
	}
	return r.status == http.StatusForbidden && (r.header.Get("Retry-After") != "" || r.header.Get("X-RateLimit-Remaining") == "0")
}

func (c *APIClient) classify(r reply, method string) error {
	switch {
	case c.throttled(r):
		return contracts.ErrThrottled
	case r.status == http.StatusUnauthorized || r.status == http.StatusForbidden:
		return contracts.ErrCredentialRejected
	case r.status >= http.StatusInternalServerError && idempotentMethod(method):
		return contracts.ErrProviderUnavailable
	case r.status >= http.StatusInternalServerError:
		return contracts.ErrOutcomeUnknown
	}
	return nil
}

func (c *APIClient) wait(ctx context.Context, attempt int, r reply) error {
	delay := contracts.Millis(c.cfg.RetryBaseBackoffMillis) << attempt
	if after, err := strconv.Atoi(r.header.Get("Retry-After")); err == nil && after > 0 {
		delay = contracts.Seconds(min(after, c.cfg.MaxRetryAfterSeconds))
	}
	delay = min(delay, contracts.Seconds(c.cfg.RetryMaxBackoffSeconds))
	return sleep(ctx, delay)
}

func retryable(err error, method string) bool {
	if errors.Is(err, contracts.ErrThrottled) {
		return true
	}
	return idempotentMethod(method) && errors.Is(err, contracts.ErrProviderUnavailable)
}

func (c *APIClient) Do(ctx context.Context, cl call) (reply, error) {
	doer, err := c.clients.For(cl.target.CAPEM)
	if err != nil {
		return reply{}, err
	}
	var last reply
	for attempt := 0; attempt < c.cfg.RetryMaxAttempts; attempt++ {
		var out reply
		out, err = c.once(ctx, doer, cl)
		if err == nil {
			err = c.classify(out, cl.method)
		}
		if err == nil || !retryable(err, cl.method) {
			return out, err
		}
		last = out
		if attempt+1 < c.cfg.RetryMaxAttempts && c.wait(ctx, attempt, last) != nil {
			return out, contracts.ErrProviderUnavailable
		}
	}
	return last, err
}

func sleep(ctx context.Context, delay contracts.Span) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
