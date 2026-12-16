/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION REST ROUTER (V.3 role 01, I-50, M-03, AP-95)

 1. Role:
    - Mounts operator endpoints behind fail-closed RBAC (resource "source-control") and fail-closed IdempotencyMiddleware on unsafe POST/PATCH routes.
    - Mounts isolated POST /webhooks/github/v1 behind M-03 (Recover -> Trace -> Deadline -> Limits -> Bounded RateLimit -> Raw HMAC handler).
 2. Invariants:
    - Operator routes fail closed (503 DEPENDENCY_UNAVAILABLE) if RBACMiddleware or IdempotencyMiddleware is absent.
    - Webhook rate limiter bounds tracked IPs via LRU/TTL eviction. Zero inline comments below this header.
*/
package restv1

import (
	"container/list"
	"context"
	"net"
	"net/http"
	"sync"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const (
	webhookMaxHeaderBytes = 16384
	webhookLimiterMaxKeys = 4096
	webhookLimiterTTL     = 10 * time.Minute
	secondsPerMinute      = 60.0
)

type SourceControlRouter struct {
	handler *SourceControlHandler
	rbac    *middleware.RBACMiddleware
	idemp   *middleware.IdempotencyMiddleware
	limiter *webhookLimiter
}

func NewSourceControlRouter(handler *SourceControlHandler, rbac *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *SourceControlRouter {
	rpm := 0
	if handler != nil {
		rpm = handler.webhookRPM
	}
	return &SourceControlRouter{
		handler: handler,
		rbac:    rbac,
		idemp:   idemp,
		limiter: newWebhookLimiter(rpm),
	}
}

func (r *SourceControlRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbac == nil {
		return func(w http.ResponseWriter, req *http.Request) {
			middleware.WriteProblem(w, req, http.StatusServiceUnavailable, constants.ErrCodeDependencyUnavailable, "authorization capability unavailable")
		}
	}
	return r.rbac.RequirePermission(authz.ResourceSourceControl, action, next)
}

func (r *SourceControlRouter) unsafe(route string, next http.HandlerFunc) http.HandlerFunc {
	return r.unsafeAction(route, authz.ActionWrite, next)
}

func (r *SourceControlRouter) unsafeAction(route string, action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.idemp == nil {
		return r.guard(action, func(w http.ResponseWriter, req *http.Request) {
			middleware.WriteProblem(w, req, http.StatusServiceUnavailable, constants.ErrCodeDependencyUnavailable, "idempotency capability unavailable")
		})
	}
	return r.guard(action, r.idemp.WrapRequired(route, next))
}

func only(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != method {
			middleware.WriteMethodNotAllowed(w, req, method)
			return
		}
		next(w, req)
	}
}

func either(first, second string, h1, h2 http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case first:
			h1(w, req)
		case second:
			h2(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, first, second)
		}
	}
}

func (r *SourceControlRouter) webhookChain(next http.HandlerFunc) http.HandlerFunc {
	h := r.rateLimitWebhook(next)
	h = r.limitsWebhook(h)
	h = r.deadlineWebhook(h)
	h = r.traceWebhook(h)
	recovered := middleware.Recover(h)
	return recovered.ServeHTTP
}

func (r *SourceControlRouter) traceWebhook(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if err := instrument.Span(req.Context(), contracts.SpanAPIPrefix+"webhook.handler", func(ctx context.Context) error {
			next(w, req.WithContext(ctx))
			return nil
		}); err != nil {
			instrument.Log(req.Context(), observability.LogLevelWarn, "webhook span failed", observability.Field{Key: "error", Value: err.Error()})
		}
	}
}

func (r *SourceControlRouter) deadlineWebhook(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Context().Err() == context.DeadlineExceeded {
			middleware.WriteApplicationProblem(w, req, sharedErrors.NewDeadlineExceededError("webhook deadline exceeded"))
			return
		}
		ctx, cancel := context.WithTimeout(req.Context(), time.Duration(r.handler.webhookTimeout))
		defer cancel()
		next(w, req.WithContext(ctx))
	}
}

func (r *SourceControlRouter) limitsWebhook(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if headerBytesCount(req.Header) > webhookMaxHeaderBytes {
			middleware.WriteProblem(w, req, http.StatusRequestHeaderFieldsTooLarge, constants.ErrCodeHeadersTooLarge, "webhook headers exceed limit")
			return
		}
		req.Body = http.MaxBytesReader(w, req.Body, r.handler.maxWebhookBody)
		next(w, req)
	}
}

func (r *SourceControlRouter) rateLimitWebhook(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if !r.limiter.allow(webhookClientKey(req)) {
			middleware.WriteProblem(w, req, http.StatusTooManyRequests, constants.ErrCodeRateLimited, "webhook rate limit exceeded")
			return
		}
		next(w, req)
	}
}

func headerBytesCount(h http.Header) int {
	total := 0
	for k, vals := range h {
		for _, v := range vals {
			total += len(k) + len(v) + 4
		}
	}
	return total
}

func webhookClientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

type webhookBucket struct {
	key        string
	tokens     float64
	lastRefill time.Time
}

type webhookLimiter struct {
	mu      sync.Mutex
	buckets map[string]*list.Element
	lru     *list.List
	rps     float64
	burst   float64
}

func newWebhookLimiter(rpm int) *webhookLimiter {
	eff := max(1, rpm)
	return &webhookLimiter{
		buckets: make(map[string]*list.Element),
		lru:     list.New(),
		rps:     float64(eff) / secondsPerMinute,
		burst:   float64(eff),
	}
}

func (l *webhookLimiter) evictExpiredOrOldest(now time.Time) {
	for l.lru.Len() > 0 {
		back := l.lru.Back()
		entry := back.Value.(*webhookBucket)
		if l.lru.Len() < webhookLimiterMaxKeys && now.Sub(entry.lastRefill) < webhookLimiterTTL {
			return
		}
		l.lru.Remove(back)
		delete(l.buckets, entry.key)
	}
}

func (l *webhookLimiter) allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if elem, ok := l.buckets[key]; ok {
		b := elem.Value.(*webhookBucket)
		b.tokens = min(l.burst, b.tokens+now.Sub(b.lastRefill).Seconds()*l.rps)
		b.lastRefill = now
		l.lru.MoveToFront(elem)
		if b.tokens < 1 {
			return false
		}
		b.tokens--
		return true
	}
	l.evictExpiredOrOldest(now)
	elem := l.lru.PushFront(&webhookBucket{key: key, tokens: l.burst - 1, lastRefill: now})
	l.buckets[key] = elem
	return true
}

func (r *SourceControlRouter) KernelRoutes() []kernel.Route {
	routes := r.webhookAndMetaRoutes()
	routes = append(routes, r.connectionRoutes()...)
	routes = append(routes, r.repositoryRoutes()...)
	routes = append(routes, r.explorerAndCIRoutes()...)
	routes = append(routes, r.commitExplorerRoutes()...)
	routes = append(routes, r.workflowRoutes()...)
	routes = append(routes, r.localGitAndDLQRoutes()...)
	return routes
}

func (r *SourceControlRouter) webhookAndMetaRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlGitHubWebhook, Handler: r.webhookChain(only(http.MethodPost, r.handler.HandleGitHubWebhook))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlProviders, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleProviders))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlDetect, Handler: r.guard(authz.ActionRead, only(http.MethodPost, r.handler.HandleDetect))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlOAuthExchange, Handler: r.unsafe(constants.EndpointSourceControlOAuthExchange, only(http.MethodPost, r.handler.HandleOAuthExchange))},
	}
}

func (r *SourceControlRouter) connectionRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlConnections, Handler: either(http.MethodGet, http.MethodPost, r.guard(authz.ActionRead, r.handler.HandleListConnections), r.unsafe(constants.EndpointSourceControlConnections, r.handler.HandleRegisterConnection))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlConnection, Handler: either(http.MethodGet, http.MethodPatch, r.guard(authz.ActionRead, r.handler.HandleGetConnection), r.unsafe(constants.EndpointSourceControlConnection, r.handler.HandleUpdateConnection))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlVerify, Handler: r.unsafe(constants.EndpointSourceControlVerify, only(http.MethodPost, r.handler.HandleVerifyConnection))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlSuspend, Handler: r.unsafe(constants.EndpointSourceControlSuspend, only(http.MethodPost, r.handler.HandleSuspendConnection))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlResume, Handler: r.unsafe(constants.EndpointSourceControlResume, only(http.MethodPost, r.handler.HandleResumeConnection))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlRevoke, Handler: r.unsafe(constants.EndpointSourceControlRevoke, only(http.MethodPost, r.handler.HandleRevokeConnection))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlOrgs, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListOrgs))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRemoteRepos, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListRemoteRepos))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlSyncRepos, Handler: r.unsafe(constants.EndpointSourceControlSyncRepos, only(http.MethodPost, r.handler.HandleSyncRepos))},
	}
}

func (r *SourceControlRouter) repositoryRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepos, Handler: either(http.MethodGet, http.MethodPost, r.guard(authz.ActionRead, r.handler.HandleListRepositories), r.unsafe(constants.EndpointSourceControlRepos, r.handler.HandleRegisterRepository))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepo, Handler: either(http.MethodGet, http.MethodDelete, r.guard(authz.ActionRead, r.handler.HandleGetRepository), r.guard(authz.ActionWrite, r.handler.HandleDeleteRepository))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlRotate, Handler: r.unsafe(constants.EndpointSourceControlRotate, only(http.MethodPost, r.handler.HandleRotateWebhookSecret))},
	}
}

func (r *SourceControlRouter) explorerAndCIRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoBranches, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListBranches))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoBranch, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleGetBranch))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoProtection, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleGetBranchProtection))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoServices, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListServices))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoDockerfileInspect, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleInspectDockerfile))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoDockerfiles, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListDockerfiles))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoCommits, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListCommits))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoCompare, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleCompareRefs))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlBindings, Handler: either(http.MethodGet, http.MethodPost, r.guard(authz.ActionRead, r.handler.HandleListBindings), r.unsafe(constants.EndpointSourceControlBindings, r.handler.HandleCreateBinding))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlBindingRuns, Handler: either(http.MethodGet, http.MethodPost, r.guard(authz.ActionRead, r.handler.HandleListRuns), r.unsafe(constants.EndpointSourceControlBindingRuns, r.handler.HandleTriggerRun))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRun, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleGetRun))},
	}
}

func (r *SourceControlRouter) commitExplorerRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoCommit, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleGetCommit))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoCommitFiles, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListCommitFiles))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoCommitDiff, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleGetCommitDiff))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoCommitWorkflows, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListCommitWorkflowRuns))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoCommitPRs, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListCommitPullRequests))},
	}
}

func (r *SourceControlRouter) workflowRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoWorkflows, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListWorkflows))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoWorkflowRuns, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListWorkflowRuns))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoWorkflowRun, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleGetWorkflowRun))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoWorkflowRunJobs, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListWorkflowRunJobs))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoWorkflowRunLogs, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleGetWorkflowRunLogs))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlRepoWorkflowRunArtifacts, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListWorkflowRunArtifacts))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlRepoWorkflowDispatch, Handler: r.unsafeAction(constants.EndpointSourceControlRepoWorkflowDispatch, authz.ActionExecute, only(http.MethodPost, r.handler.HandleDispatchWorkflow))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlRepoWorkflowRunRerun, Handler: r.unsafeAction(constants.EndpointSourceControlRepoWorkflowRunRerun, authz.ActionExecute, only(http.MethodPost, r.handler.HandleRerunWorkflow))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlRepoWorkflowRunRerunFail, Handler: r.unsafeAction(constants.EndpointSourceControlRepoWorkflowRunRerunFail, authz.ActionExecute, only(http.MethodPost, r.handler.HandleRerunFailedJobs))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlRepoWorkflowRunCancel, Handler: r.unsafeAction(constants.EndpointSourceControlRepoWorkflowRunCancel, authz.ActionExecute, only(http.MethodPost, r.handler.HandleCancelWorkflowRun))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlRepoBuildWorkflowProposal, Handler: r.unsafe(constants.EndpointSourceControlRepoBuildWorkflowProposal, only(http.MethodPost, r.handler.HandleProposeBuildWorkflow))},
	}
}

func (r *SourceControlRouter) localGitAndDLQRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlLocalClone, Handler: r.unsafeAction(constants.EndpointSourceControlLocalClone, authz.ActionExecute, only(http.MethodPost, r.handler.HandleLocalClone))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlLocalFetch, Handler: r.unsafeAction(constants.EndpointSourceControlLocalFetch, authz.ActionExecute, only(http.MethodPost, r.handler.HandleLocalFetch))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlLocalCheckout, Handler: r.unsafeAction(constants.EndpointSourceControlLocalCheckout, authz.ActionExecute, only(http.MethodPost, r.handler.HandleLocalCheckout))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlLocalPull, Handler: r.unsafeAction(constants.EndpointSourceControlLocalPull, authz.ActionExecute, only(http.MethodPost, r.handler.HandleLocalPull))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlLocalCommit, Handler: r.unsafeAction(constants.EndpointSourceControlLocalCommit, authz.ActionExecute, only(http.MethodPost, r.handler.HandleLocalCommit))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlLocalPush, Handler: r.unsafeAction(constants.EndpointSourceControlLocalPush, authz.ActionExecute, only(http.MethodPost, r.handler.HandleLocalPush))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlLocalCompare, Handler: r.unsafeAction(constants.EndpointSourceControlLocalCompare, authz.ActionExecute, only(http.MethodPost, r.handler.HandleLocalCompare))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlLocalStatus, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleLocalStatus))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlLocalJobs, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleLocalJobs))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlLocalJob, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleLocalJobDetail))},
		{Method: http.MethodGet, Pattern: constants.EndpointSourceControlWebhookDLQ, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListWebhookDLQ))},
		{Method: http.MethodPost, Pattern: constants.EndpointSourceControlWebhookReplay, Handler: r.unsafeAction(constants.EndpointSourceControlWebhookReplay, authz.ActionWrite, only(http.MethodPost, r.handler.HandleReplayWebhookDLQ))},
	}
}

func (r *SourceControlRouter) RegisterRoutes(mux *http.ServeMux) {
	seen := make(map[string]bool)
	for _, route := range r.KernelRoutes() {
		if seen[route.Pattern] {
			continue
		}
		seen[route.Pattern] = true
		mux.Handle(route.Pattern, route.Handler.(http.HandlerFunc))
	}
}
