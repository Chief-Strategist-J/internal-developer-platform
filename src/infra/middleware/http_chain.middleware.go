/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HTTP CONTRACT CHAIN MIDDLEWARE (AP-20, AP-35, AP-85..AP-87)

 1. Role (Layer 1, G-05):
    - Enforces outer-edge transport guardrails in strict III-A.3 precedence order:
    Recover -> Deadline (504) -> Header/Body limits (431/413) -> CORS (AP-87) ->
    Pre-auth client rate limit (429) -> correlation header format (400).
    Accept/Content-Type/API-Version checks (406/415/400) run after authentication and
    authorization inside RBACMiddleware so 401/403 win (III-A.3 steps 4-7 before step 9).
    - Also enforces PostAuthRateLimit for principal/agent rate limiting after RBAC auth.
 2. Invariants:
    - Zero src/app/ or src/features/ imports; <= 30 lines per function; zero inline comments.
*/
package middleware

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type tokenBucket struct {
	tokens     float64
	lastRefill time.Time
}

type rateLimiter struct {
	mu        sync.Mutex
	buckets   map[string]*tokenBucket
	rps       float64
	burst     float64
	lastSweep time.Time
}

const rateLimiterSweepInterval = time.Minute

func (rl *rateLimiter) evictRefilled(now time.Time) {
	if now.Sub(rl.lastSweep) < rateLimiterSweepInterval {
		return
	}
	rl.lastSweep = now
	for key, b := range rl.buckets {
		if b.tokens+now.Sub(b.lastRefill).Seconds()*rl.rps >= rl.burst {
			delete(rl.buckets, key)
		}
	}
}

var requestIDRegexp atomic.Pointer[regexp.Regexp]

var (
	postAuthMu           sync.Mutex
	postAuthUserLimiter  *rateLimiter
	postAuthAgentLimiter *rateLimiter
)

func configurePostAuthLimiters(cfg config.APIRateLimitConfig) {
	postAuthMu.Lock()
	defer postAuthMu.Unlock()
	postAuthUserLimiter = newRateLimiter(cfg.PrincipalRPS, cfg.PrincipalBurst)
	postAuthAgentLimiter = newRateLimiter(cfg.AgentRPS, cfg.AgentBurst)
}

func AllowPrincipalRequest(subjectID, tenantID, subjectType string) bool {
	postAuthMu.Lock()
	if postAuthUserLimiter == nil || postAuthAgentLimiter == nil {
		rl := CurrentAPIConfig().RateLimit
		postAuthUserLimiter = newRateLimiter(rl.PrincipalRPS, rl.PrincipalBurst)
		postAuthAgentLimiter = newRateLimiter(rl.AgentRPS, rl.AgentBurst)
	}
	limiter := postAuthUserLimiter
	if strings.EqualFold(subjectType, constants.SubjectTypeAgent) {
		limiter = postAuthAgentLimiter
	}
	postAuthMu.Unlock()
	return limiter.allow(tenantID + "|" + subjectID)
}

// shortcut: buckets live in this process, so N API replicas allow N times the limit; share them in Redis if the limit must be exact.
func newRateLimiter(rps, burst int) *rateLimiter {
	return &rateLimiter{
		buckets: make(map[string]*tokenBucket),
		rps:     float64(rps),
		burst:   float64(burst),
	}
}

func (rl *rateLimiter) allow(key string) bool {
	if rl == nil || rl.rps <= 0 || rl.burst <= 0 {
		return true
	}
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.evictRefilled(now)
	b, ok := rl.buckets[key]
	if !ok {
		rl.buckets[key] = &tokenBucket{tokens: rl.burst - 1, lastRefill: now}
		return true
	}
	elapsed := now.Sub(b.lastRefill).Seconds()
	b.tokens += elapsed * rl.rps
	if b.tokens > rl.burst {
		b.tokens = rl.burst
	}
	b.lastRefill = now
	if b.tokens < 1 {
		return false
	}
	b.tokens -= 1
	return true
}

func Recover(next http.Handler) http.Handler {
	return recoverMiddleware(next)
}

func ContractChain(cfg config.APIConfig, next http.Handler) http.Handler {
	ConfigureAPIContract(cfg)
	configurePostAuthLimiters(cfg.RateLimit)
	requestIDRegexp.Store(compileRequestIDPattern(cfg.RequestID.Format))
	preAuthLimiter := newRateLimiter(cfg.RateLimit.PreAuthRPS, cfg.RateLimit.PreAuthBurst)
	return recoverMiddleware(corsMiddleware(cfg.CORS, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, cancel, admitted := admit(w, r, cfg, preAuthLimiter, deadlineForRequest(cfg.Deadlines, r))
		defer cancel()
		if !admitted {
			return
		}
		req.Body = http.MaxBytesReader(w, req.Body, cfg.Limits.MaxBodyBytes)
		next.ServeHTTP(w, req)
	})))
}

func WebhookChain(cfg config.APIConfig, verifier func(*http.Request) error, next http.Handler) http.Handler {
	ConfigureAPIContract(cfg)
	preAuthLimiter := newRateLimiter(cfg.RateLimit.PreAuthRPS, cfg.RateLimit.PreAuthBurst)
	webhookDL := time.Duration(cfg.Deadlines.WebhookSeconds) * time.Second
	return recoverMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, cancel, admitted := admit(w, r, cfg, preAuthLimiter, webhookDL)
		defer cancel()
		if !admitted {
			return
		}
		req.Body = http.MaxBytesReader(w, req.Body, cfg.Limits.MaxBodyBytes)
		if verifier != nil {
			if err := verifier(req); err != nil {
				writeWebhookAuthError(w, req, err)
				return
			}
		}
		next.ServeHTTP(w, req)
	}))
}

func admit(w http.ResponseWriter, r *http.Request, cfg config.APIConfig, limiter *rateLimiter, timeout time.Duration) (req *http.Request, cancel context.CancelFunc, admitted bool) {
	instrument.Step(r.Context(), "middleware.deadline", func(context.Context) string {
		var ctx context.Context
		ctx, cancel = attachIngressContext(r, timeout)
		req = r.WithContext(ctx)
		return ""
	})
	instrument.Step(req.Context(), "middleware.limits", func(ctx context.Context) string {
		if admitted = !rejectChainViolations(w, req.WithContext(ctx), cfg, limiter); !admitted {
			return instrument.ErrorTypeClient
		}
		return ""
	})
	return req, cancel, admitted
}

func writeWebhookAuthError(w http.ResponseWriter, r *http.Request, err error) {
	if appErr, ok := sharedErrors.AsApplicationError(err); ok {
		WriteApplicationProblem(w, r, appErr)
		return
	}
	WriteApplicationProblem(w, r, sharedErrors.NewUnauthorizedError("webhook signature verification failed"))
}

func attachIngressContext(r *http.Request, timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx := withIngressStartTime(r.Context())
	if timeout <= 0 {
		return ctx, func() {}
	}
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, timeout)
}

func deadlineForRequest(deadlines config.APIDeadlinesConfig, r *http.Request) time.Duration {
	sec := deadlines.DefaultSeconds
	if r != nil {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			if deadlines.ReadSeconds > 0 {
				sec = deadlines.ReadSeconds
			}
		default:
			if deadlines.WriteSeconds > 0 {
				sec = deadlines.WriteSeconds
			}
		}
	}
	return time.Duration(sec) * time.Second
}

func isHealthProbePath(path string) bool {
	return path == constants.EndpointHealthz ||
		path == constants.EndpointReadyz ||
		path == constants.EndpointHealthLive ||
		path == constants.EndpointHealthReady ||
		path == constants.EndpointHealthStartup
}

func rejectChainViolations(w http.ResponseWriter, r *http.Request, cfg config.APIConfig, limiter *rateLimiter) bool {
	if r.Context().Err() == context.DeadlineExceeded {
		instrument.AddEvent(r.Context(), "contract_chain.rejected", attribute.String("reason", constants.ErrCodeDeadlineExceeded))
		WriteApplicationProblem(w, r, sharedErrors.NewDeadlineExceededError("The request deadline had already passed on arrival. Resend the request with a longer deadline."))
		return true
	}
	if exceedsHeaderBytes(r.Header, cfg.Limits.MaxHeaderBytes) {
		instrument.AddEvent(r.Context(), "contract_chain.rejected", attribute.String("reason", constants.ErrCodeHeadersTooLarge))
		WriteProblem(w, r, http.StatusRequestHeaderFieldsTooLarge, constants.ErrCodeHeadersTooLarge, "The request headers exceed the allowed size. Remove unneeded headers or cookies and resend.")
		return true
	}
	if !isHealthProbePath(r.URL.Path) && !limiter.allow(rateLimitKey(r, cfg.RateLimit.TrustForwardedFor)) {
		instrument.AddEvent(r.Context(), "contract_chain.rejected", attribute.String("reason", constants.ErrCodeRateLimited))
		WriteProblem(w, r, http.StatusTooManyRequests, constants.ErrCodeRateLimited, "The client rate limit was exceeded. Slow down, wait for the Retry-After interval, then resend.")
		return true
	}
	return false
}

func requestIDPattern() *regexp.Regexp {
	if p := requestIDRegexp.Load(); p != nil {
		return p
	}
	return compileRequestIDPattern(CurrentAPIConfig().RequestID.Format)
}

func rejectNegotiationAndMedia(w http.ResponseWriter, r *http.Request, pattern *regexp.Regexp) bool {
	if !acceptsJSON(r.Header.Get(constants.HeaderAccept)) {
		instrument.AddEvent(r.Context(), "contract_chain.rejected", attribute.String("reason", constants.ErrCodeNotAcceptable))
		WriteProblem(w, r, http.StatusNotAcceptable, constants.ErrCodeNotAcceptable, "Only application/json responses are available. Send Accept: application/json (or omit Accept) and resend.")
		return true
	}
	if !hasValidMutationContentType(r) {
		instrument.AddEvent(r.Context(), "contract_chain.rejected", attribute.String("reason", constants.ErrCodeUnsupportedMediaType))
		WriteProblem(w, r, http.StatusUnsupportedMediaType, constants.ErrCodeUnsupportedMediaType, "The request Content-Type is not supported. Send Content-Type: application/json (application/merge-patch+json for PATCH) and resend.")
		return true
	}
	if !validDiagnosticHeaders(r, pattern) {
		instrument.AddEvent(r.Context(), "contract_chain.rejected", attribute.String("reason", constants.ErrCodeValidationFailed))
		WriteProblem(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "X-Request-Id, X-Correlation-Id or X-Causation-Id has an invalid format. Use 1 to 128 characters from A-Z a-z 0-9 . _ : - (see api.request_id.format) or omit the header.")
		return true
	}
	if !matchesPathAPIVersion(r) {
		instrument.AddEvent(r.Context(), "contract_chain.rejected", attribute.String("reason", constants.ErrCodeAPIVersionMismatch))
		WriteApplicationProblem(w, r, sharedErrors.NewAPIVersionMismatchError("The X-Api-Version header differs from the version in the URL path. Remove the header or set it to the version in the path."))
		return true
	}
	return false
}

func hasValidMutationContentType(r *http.Request) bool {
	if r.Method != http.MethodPost && r.Method != http.MethodPatch && r.Method != http.MethodPut {
		return true
	}
	ct := strings.TrimSpace(r.Header.Get(constants.HeaderContentType))
	if ct == "" {
		return r.ContentLength <= 0
	}
	lower := strings.ToLower(ct)
	if r.Method == http.MethodPatch && strings.HasPrefix(lower, "application/merge-patch+json") {
		return true
	}
	return strings.HasPrefix(lower, constants.ContentTypeJSON)
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				observability.GetLogger().Error(r.Context(), "panic recovered in HTTP handler",
					observability.String("panic", fmt.Sprint(rec)),
					observability.String("stack", string(debug.Stack())),
				)
				if span := observability.CurrentSpan(r.Context()); span != nil && span.IsRecording() {
					observability.RecordError(span, fmt.Errorf("panic recovered: %v", rec))
				}
				WriteProblem(w, r, http.StatusInternalServerError, constants.ErrCodeInternalError, "internal server error")
			}
		}()
		instrument.Step(r.Context(), "middleware.recover", func(context.Context) string { return "" })
		next.ServeHTTP(w, r)
	})
}

func corsMiddleware(corsCfg config.APICORSConfig, next http.Handler) http.Handler {
	allowed := make(map[string]bool, len(corsCfg.AllowedOrigins))
	for _, origin := range corsCfg.AllowedOrigins {
		if trimmed := strings.TrimSpace(origin); trimmed != "" && trimmed != "*" {
			allowed[trimmed] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get(constants.HeaderOrigin))
		if origin != "" && allowed[origin] {
			w.Header().Set(constants.HeaderCORSAllowOrigin, origin)
			w.Header().Set(constants.HeaderVary, constants.HeaderOrigin)
			w.Header().Set(constants.HeaderCORSAllowCredentials, "true")
			w.Header().Set(constants.HeaderCORSAllowHeaders, constants.CORSAllowHeadersValue)
			w.Header().Set(constants.HeaderCORSAllowMethods, constants.CORSAllowMethodsValue)
			w.Header().Set("Access-Control-Expose-Headers", "X-Trace-Id, X-Span-Id, X-Request-Id, X-Correlation-Id, X-Next-Cursor, traceparent, tracestate")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func compileRequestIDPattern(raw string) *regexp.Regexp {
	if raw == "" {
		raw = config.DefaultAPIConfig().RequestID.Format
	}
	re, err := regexp.Compile(raw)
	if err != nil {
		return regexp.MustCompile(config.DefaultAPIConfig().RequestID.Format)
	}
	return re
}

func exceedsHeaderBytes(hdr http.Header, maxBytes int) bool {
	if maxBytes <= 0 {
		return false
	}
	total := 0
	for k, vals := range hdr {
		for _, v := range vals {
			total += len(k) + len(v) + 4
		}
	}
	return total > maxBytes
}

func rateLimitKey(r *http.Request, trustForwardedFor bool) string {
	if trustForwardedFor {
		hops := strings.Split(r.Header.Get(headerForwardedFor), ",")
		if last := strings.TrimSpace(hops[len(hops)-1]); last != "" {
			return last
		}
	}
	return clientKeyFromRequest(r)
}

const headerForwardedFor = "X-Forwarded-For"

func clientKeyFromRequest(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func acceptsJSON(accept string) bool {
	trimmed := strings.TrimSpace(accept)
	if trimmed == "" || strings.Contains(trimmed, "*/*") || strings.Contains(trimmed, "application/json") || strings.Contains(trimmed, "application/*") {
		return true
	}
	return false
}

func validDiagnosticHeaders(r *http.Request, pattern *regexp.Regexp) bool {
	for _, h := range []string{constants.HeaderXRequestID, constants.HeaderXCorrelationID, constants.HeaderXCausationID} {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" && !pattern.MatchString(v) {
			return false
		}
	}
	return true
}

func matchesPathAPIVersion(r *http.Request) bool {
	hdrVer := strings.TrimSpace(r.Header.Get(constants.HeaderXAPIVersion))
	if hdrVer == "" {
		return true
	}
	if strings.HasPrefix(r.URL.Path, "/v1/") || strings.HasPrefix(r.URL.Path, "/api/v1/") {
		return strings.EqualFold(hdrVer, "v1")
	}
	return true
}

type probeWriter struct {
	hdr  http.Header
	code int
}

func (p *probeWriter) Header() http.Header { return p.hdr }
func (p *probeWriter) Write(b []byte) (int, error) {
	if p.code == 0 {
		p.code = http.StatusOK
	}
	return len(b), nil
}
func (p *probeWriter) WriteHeader(code int) { p.code = code }

func newProbeRequest(ctx context.Context, method, path string) *http.Request {
	return (&http.Request{
		Method:     method,
		URL:        &url.URL{Path: path},
		Header:     make(http.Header),
		RemoteAddr: "127.0.0.1:1234",
	}).WithContext(ctx)
}

func VerifyHTTPChain(cfg config.APIConfig) error {
	prev := CurrentAPIConfig()
	defer ConfigureAPIContract(prev)
	probeCfg := cfg
	probeCfg.Limits.MaxHeaderBytes = 128
	probeCfg.RateLimit.PreAuthRPS = 1
	probeCfg.RateLimit.PreAuthBurst = 1
	h := ContractChain(probeCfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/panic" {
			panic("probe")
		}
		if _, ok := ingressStartTimeFromContext(r.Context()); !ok {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	return verifyChainProbes(h, true)
}

func VerifyWebhookChain(cfg config.APIConfig) error {
	prev := CurrentAPIConfig()
	defer ConfigureAPIContract(prev)
	probeCfg := cfg
	probeCfg.Limits.MaxHeaderBytes = 128
	probeCfg.RateLimit.PreAuthRPS = 1
	probeCfg.RateLimit.PreAuthBurst = 1
	h := WebhookChain(probeCfg, probeWebhookVerifier, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/panic" {
			panic("probe")
		}
		w.WriteHeader(http.StatusOK)
	}))
	if err := verifyChainProbes(h, false); err != nil {
		return err
	}
	return verifyWebhookRejectedProbe(h)
}

func probeWebhookVerifier(r *http.Request) error {
	if r.Header.Get("X-Webhook-Verified") != "true" {
		return sharedErrors.NewUnauthorizedError("missing probe signature")
	}
	return nil
}

func verifyWebhookRejectedProbe(h http.Handler) error {
	unauth := newProbeRequest(context.Background(), http.MethodPost, "/webhooks/probe")
	unauth.RemoteAddr = "127.0.0.4:9001"
	pw := &probeWriter{hdr: make(http.Header)}
	h.ServeHTTP(pw, unauth)
	if pw.code != http.StatusUnauthorized {
		return fmt.Errorf("m-03 webhook chain failed to reject unverified webhook: got %d", pw.code)
	}
	return nil
}

type chainProbe struct {
	name string
	req  func() *http.Request
	want int
}

func buildChainProbes(dlCtx context.Context) []chainProbe {
	return []chainProbe{
		{"deadline", func() *http.Request { return newProbeRequest(dlCtx, http.MethodGet, "/v1/probe") }, http.StatusGatewayTimeout},
		{"header", func() *http.Request {
			r := newProbeRequest(context.Background(), http.MethodGet, "/v1/probe")
			r.Header.Set("X-Big", strings.Repeat("a", 256))
			return r
		}, http.StatusRequestHeaderFieldsTooLarge},
		{"panic", func() *http.Request {
			r := newProbeRequest(context.Background(), http.MethodPost, "/panic")
			r.RemoteAddr = "127.0.0.2:9002"
			r.Header.Set("X-Webhook-Verified", "true")
			return r
		}, http.StatusInternalServerError},
		{"valid", func() *http.Request {
			r := newProbeRequest(context.Background(), http.MethodPost, "/v1/probe")
			r.RemoteAddr = "127.0.0.3:9003"
			r.Header.Set("X-Webhook-Verified", "true")
			return r
		}, http.StatusOK},
	}
}

func verifyChainProbes(h http.Handler, isHTTP bool) error {
	dlCtx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	for _, tc := range buildChainProbes(dlCtx) {
		pw := &probeWriter{hdr: make(http.Header)}
		h.ServeHTTP(pw, tc.req())
		if pw.code != tc.want {
			return fmt.Errorf("chain probe %s (http=%v): got %d want %d", tc.name, isHTTP, pw.code, tc.want)
		}
	}
	return nil
}
