/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITHUB SAFE HTTP CLIENT (I-56, I-146, I-147, I-157, H-41, R-01)

 1. Role:
    - Pooled, per-tenant fair-share rate-limited, SSRF-pinned GitHub REST client composed via resilience.ResilienceExecutor.
 2. Invariants:
    - Reuses pooled *http.Transport/*http.Client per CA bundle SHA-256; blocks cross-host redirects (I-146) and caps body bytes (I-147).
    - Wraps calls with Tracing -> ReadCache (GET only) -> CircuitBreaker -> Bulkhead -> Retry (jitter + 0.10 retry budget) -> Timeout.
    - Maps HTTP 422 to ErrKindInvalid (never conflict). Zero inline comments below this header.
*/
package github

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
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
	"sync"
	"syscall"
	"time"

	"golang.org/x/time/rate"

	"internal-developer-platform/src/infra/clients/resilience"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	defaultTimeout            = 15 * time.Second
	defaultMaxBytes           = 4 * 1024 * 1024
	defaultMaxDiffBytes       = 1048576
	defaultMaxLogBytes        = 2097152
	defaultMaxLogArchiveBytes = 8388608
	defaultMaxLogEntries      = 256
	defaultMaxLogUncompressed = 16777216
	defaultRPS                = 20
	defaultRetryMax           = 3
	defaultBaseBackoff        = 200 * time.Millisecond
	defaultMaxBackoff         = 5 * time.Second
	defaultMaxAfter           = 15 * time.Second
	retryBudgetRatio          = 0.10
	maxBulkheadInflight       = 64
	maxLimiterTenants         = 2048
	maxLimiterTenantsHard     = 4096
	maxReadCacheEntries       = 512
	defaultCacheMaxBytes      = 16777216
	limiterIdleTTL            = 15 * time.Minute
	githubAPIVersion          = "2022-11-28"
	githubAcceptHeader        = "application/vnd.github+json"
	cgnatCIDR                 = "100.64.0.0/10"
)

var ErrLimiterSaturated = errors.New("github client: every tenant rate limiter is active and the hard tenant cap is reached")

type tenantLimiterEntry struct {
	tenantID string
	limiter  *rate.Limiter
	lastUsed time.Time
}

type tenantRateLimiter struct {
	mu      sync.Mutex
	entries map[string]*list.Element
	lru     *list.List
	rps     rate.Limit
	burst   int
}

func newTenantRateLimiter(rps int) *tenantRateLimiter {
	eff := max(1, rps)
	return &tenantRateLimiter{
		entries: make(map[string]*list.Element),
		lru:     list.New(),
		rps:     rate.Limit(eff),
		burst:   eff,
	}
}

func (l *tenantRateLimiter) wait(ctx context.Context, tenantID string) error {
	key := strings.TrimSpace(tenantID)
	if key == "" {
		key = "_default"
	}
	lim, err := l.getOrCreate(key)
	if err != nil {
		return err
	}
	return lim.Wait(ctx)
}

func (l *tenantRateLimiter) getOrCreate(key string) (*rate.Limiter, error) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if elem, ok := l.entries[key]; ok {
		entry := elem.Value.(*tenantLimiterEntry)
		entry.lastUsed = now
		l.lru.MoveToFront(elem)
		return entry.limiter, nil
	}
	l.evictIdle(now)
	if l.lru.Len() >= maxLimiterTenantsHard {
		return nil, ErrLimiterSaturated
	}
	entry := &tenantLimiterEntry{tenantID: key, limiter: rate.NewLimiter(l.rps, l.burst), lastUsed: now}
	l.entries[key] = l.lru.PushFront(entry)
	return entry.limiter, nil
}

func (l *tenantRateLimiter) evictIdle(now time.Time) {
	for l.lru.Len() >= maxLimiterTenants {
		back := l.lru.Back()
		old := back.Value.(*tenantLimiterEntry)
		if now.Sub(old.lastUsed) < limiterIdleTTL {
			return
		}
		l.lru.Remove(back)
		delete(l.entries, old.tenantID)
	}
}

type cachedReply struct {
	key     string
	reply   rawReply
	expires time.Time
	size    int64
}

type readCache struct {
	mu       sync.Mutex
	entries  map[string]*list.Element
	lru      *list.List
	ttl      time.Duration
	maxBytes int64
	bytes    int64
}

func newReadCache(ttl time.Duration, maxBytes int64) *readCache {
	return &readCache{entries: make(map[string]*list.Element), lru: list.New(), ttl: ttl, maxBytes: maxBytes}
}

func (rc *readCache) remove(elem *list.Element) {
	entry := rc.lru.Remove(elem).(*cachedReply)
	delete(rc.entries, entry.key)
	rc.bytes -= entry.size
}

func replySize(key string, rep rawReply) int64 {
	return int64(len(key) + len(rep.body))
}

func (rc *readCache) get(key string) (rawReply, bool) {
	if rc == nil || rc.ttl <= 0 {
		return rawReply{}, false
	}
	now := time.Now()
	rc.mu.Lock()
	defer rc.mu.Unlock()
	elem, ok := rc.entries[key]
	if !ok {
		return rawReply{}, false
	}
	entry := elem.Value.(*cachedReply)
	if now.After(entry.expires) {
		rc.remove(elem)
		return rawReply{}, false
	}
	rc.lru.MoveToFront(elem)
	return entry.reply, true
}

func (rc *readCache) put(key string, rep rawReply) {
	size := replySize(key, rep)
	if rc == nil || rc.ttl <= 0 || size > rc.maxBytes {
		return
	}
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if elem, ok := rc.entries[key]; ok {
		rc.remove(elem)
	}
	for rc.lru.Len() >= maxReadCacheEntries || rc.bytes+size > rc.maxBytes {
		rc.remove(rc.lru.Back())
	}
	entry := &cachedReply{key: key, reply: rep, expires: time.Now().Add(rc.ttl), size: size}
	rc.entries[key] = rc.lru.PushFront(entry)
	rc.bytes += size
}

type Client struct {
	cfg          Config
	limiter      *tenantRateLimiter
	executor     *resilience.ResilienceExecutor
	cache        *readCache
	poolMu       sync.RWMutex
	clients      map[string]*http.Client
	probeClients map[string]*http.Client
}

func NewClient(cfg Config) *Client {
	cfg = normalizeConfig(cfg)
	rc := resilience.DefaultResilienceConfig()
	rc.Provider = "github"
	rc.MaxConcurrentRequests = cfg.MaxConcurrentRequests
	rc.RetryMaxBudgetRatio = cfg.RetryBudgetRatio
	rc.MaxRetries = cfg.RetryMaxAttempts
	rc.BackoffBase = cfg.RetryBaseBackoff
	rc.BackoffMax = cfg.RetryMaxBackoff
	rc.MaxRetryAfter = cfg.MaxRetryAfter
	return &Client{
		cfg:          cfg,
		limiter:      newTenantRateLimiter(cfg.RequestsPerSecond),
		executor:     resilience.NewResilienceExecutor(rc),
		cache:        newReadCache(cfg.CacheTTL, cfg.CacheMaxBytes),
		clients:      make(map[string]*http.Client),
		probeClients: make(map[string]*http.Client),
	}
}

func normalizeConfig(cfg Config) Config {
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	if cfg.MaxResponseBytes <= 0 {
		cfg.MaxResponseBytes = defaultMaxBytes
	}
	if cfg.MaxDiffBytes <= 0 {
		cfg.MaxDiffBytes = defaultMaxDiffBytes
	}
	if cfg.CacheMaxBytes <= 0 {
		cfg.CacheMaxBytes = defaultCacheMaxBytes
	}
	if cfg.MaxConcurrentRequests <= 0 {
		cfg.MaxConcurrentRequests = maxBulkheadInflight
	}
	if cfg.RetryBudgetRatio <= 0 {
		cfg.RetryBudgetRatio = retryBudgetRatio
	}
	cfg.LogDownload = normalizeLogConfig(cfg.LogDownload)
	return normalizeRetryConfig(cfg)
}

func normalizeLogConfig(lc LogDownloadConfig) LogDownloadConfig {
	if lc.MaxLogBytes <= 0 {
		lc.MaxLogBytes = defaultMaxLogBytes
	}
	if lc.MaxArchiveBytes <= 0 {
		lc.MaxArchiveBytes = defaultMaxLogArchiveBytes
	}
	if lc.MaxArchiveEntries <= 0 {
		lc.MaxArchiveEntries = defaultMaxLogEntries
	}
	if lc.MaxUncompressedBytes <= 0 {
		lc.MaxUncompressedBytes = defaultMaxLogUncompressed
	}
	return lc
}

func normalizeRetryConfig(cfg Config) Config {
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
	return c.pooledClient(c.clients, caPEM, false)
}

func (c *Client) probeHTTPClient(caPEM string) (*http.Client, error) {
	return c.pooledClient(c.probeClients, caPEM, true)
}

func (c *Client) pooledClient(pool map[string]*http.Client, caPEM string, returnRedirect bool) (*http.Client, error) {
	trimmed := strings.TrimSpace(caPEM)
	sum := sha256.Sum256([]byte(trimmed))
	key := hex.EncodeToString(sum[:])
	c.poolMu.RLock()
	if hc, ok := pool[key]; ok {
		c.poolMu.RUnlock()
		return hc, nil
	}
	c.poolMu.RUnlock()
	hc, err := c.buildPooledHTTPClient(trimmed, returnRedirect)
	if err != nil {
		return nil, err
	}
	c.poolMu.Lock()
	defer c.poolMu.Unlock()
	if existing, ok := pool[key]; ok {
		return existing, nil
	}
	pool[key] = hc
	return hc, nil
}

func (c *Client) buildPooledHTTPClient(caPEM string, returnRedirect bool) (*http.Client, error) {
	transport, err := c.buildTransport(caPEM)
	if err != nil {
		return nil, err
	}
	cfg := resilience.HTTPClientConfig{Timeout: c.cfg.Timeout, BlockRedirects: !returnRedirect, ReturnLastRedirect: returnRedirect, Transport: transport}
	return resilience.NewHTTPClient(cfg), nil
}

func (c *Client) buildTransport(caPEM string) (*http.Transport, error) {
	dialer := &net.Dialer{Control: c.dialControl}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if caPEM != "" {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(caPEM)) {
			return nil, &APIError{StatusCode: http.StatusBadRequest, Kind: ErrKindInvalid}
		}
		tlsCfg.RootCAs = pool
	}
	return &http.Transport{
		DialContext:         dialer.DialContext,
		TLSClientConfig:     tlsCfg,
		Proxy:               nil,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}, nil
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
	opts       RequestOptions
	method     string
	path       string
	query      url.Values
	body       []byte
	maxBytes   int
	rawFullURL string
	unauth     bool
}

type rawReply struct {
	status int
	body   []byte
	header http.Header
}

func cacheKeyFor(rc rawCall) string {
	tokHash := sha256.Sum256([]byte(rc.opts.Token))
	accept := rc.opts.Headers["Accept"]
	return rc.opts.TenantID + "|" + rc.opts.BaseURL + rc.path + "?" + rc.query.Encode() + "|" + accept + "|" + hex.EncodeToString(tokHash[:8])
}

func (c *Client) doRaw(ctx context.Context, rc rawCall) (rawReply, error) {
	return c.doRawWithClient(ctx, rc, false)
}

func (c *Client) doProbeRaw(ctx context.Context, rc rawCall) (rawReply, error) {
	return c.doRawWithClient(ctx, rc, true)
}

func (c *Client) doRawWithClient(ctx context.Context, rc rawCall, probe bool) (rawReply, error) {
	if rc.method == http.MethodGet && !probe && !rc.unauth {
		if cached, ok := c.cache.get(cacheKeyFor(rc)); ok {
			return cached, nil
		}
	}
	hc, err := c.selectPoolClient(rc.opts.CAPEM, probe)
	if err != nil {
		return rawReply{}, err
	}
	out, apiErr, execErr := c.runResilient(ctx, hc, rc)
	if execErr == nil {
		if rc.method == http.MethodGet && !probe && !rc.unauth {
			c.cache.put(cacheKeyFor(rc), out)
		}
		return out, nil
	}
	if apiErr != nil {
		return out, apiErr
	}
	return out, mapExecutorErr(execErr)
}

func (c *Client) selectPoolClient(caPEM string, probe bool) (*http.Client, error) {
	if probe {
		return c.probeHTTPClient(caPEM)
	}
	return c.httpClient(caPEM)
}

func (c *Client) runResilient(ctx context.Context, hc *http.Client, rc rawCall) (rawReply, error, error) {
	var out rawReply
	var apiErr error
	execErr := c.executor.Execute(ctx, isIdempotent(rc.method), func(callCtx context.Context) error {
		rep, callErr := c.executeAttempt(callCtx, hc, rc)
		out, apiErr = rep, callErr
		return wrapRetryableError(callErr, rc.method)
	})
	return out, apiErr, execErr
}

func (c *Client) executeAttempt(ctx context.Context, hc *http.Client, rc rawCall) (rawReply, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	out, callErr := c.attemptRaw(callCtx, hc, rc)
	if callErr == nil {
		callErr = classifyReply(out, rc.method)
	}
	return out, callErr
}

func wrapRetryableError(err error, method string) error {
	if err == nil {
		return nil
	}
	if shouldRetry(err, method) {
		return sharedErrors.NewDownstreamUnavailableError("retryable github failure")
	}
	return err
}

func mapExecutorErr(err error) error {
	if appErr, ok := sharedErrors.AsApplicationError(err); ok {
		if appErr.StatusCode == http.StatusTooManyRequests {
			return &APIError{StatusCode: http.StatusTooManyRequests, Kind: ErrKindThrottled}
		}
		return &APIError{StatusCode: appErr.StatusCode, Kind: ErrKindUnavailable}
	}
	return &APIError{StatusCode: http.StatusServiceUnavailable, Kind: ErrKindUnavailable}
}

func (c *Client) attemptRaw(ctx context.Context, hc *http.Client, rc rawCall) (rawReply, error) {
	if err := c.limiter.wait(ctx, rc.opts.TenantID); err != nil {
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
	capBytes := c.effectiveMaxBytes(rc.maxBytes)
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, int64(capBytes)+1))
	if readErr != nil {
		return rawReply{}, mapTransportErr(readErr, rc.method)
	}
	if len(raw) > capBytes {
		return rawReply{}, &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindTooLarge}
	}
	return rawReply{status: resp.StatusCode, body: raw, header: resp.Header}, nil
}

func (c *Client) effectiveMaxBytes(override int) int {
	if override > 0 {
		return override
	}
	return c.cfg.MaxResponseBytes
}

func (c *Client) buildRequest(ctx context.Context, rc rawCall) (*http.Request, error) {
	full := strings.TrimRight(rc.opts.BaseURL, "/") + rc.path
	if rc.rawFullURL != "" {
		full = rc.rawFullURL
	} else if err := c.validateURL(full, rc.opts.AllowedHosts); err != nil {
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
	if rc.rawFullURL == "" && len(rc.query) > 0 {
		req.URL.RawQuery = rc.query.Encode()
	}
	applyHeaders(req, rc)
	return req, nil
}

func applyHeaders(req *http.Request, rc rawCall) {
	if rc.unauth {
		req.Header.Del("Authorization")
		req.Header.Del("Cookie")
		req.Header.Del("X-API-Key")
		return
	}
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
	case r.status == http.StatusConflict:
		return &APIError{StatusCode: r.status, Kind: ErrKindConflict}
	case r.status == http.StatusUnprocessableEntity:
		return &APIError{StatusCode: r.status, Kind: ErrKindInvalid}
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

func decodeJSON[T any](raw []byte) (T, error) {
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindUnavailable}
	}
	return out, nil
}
