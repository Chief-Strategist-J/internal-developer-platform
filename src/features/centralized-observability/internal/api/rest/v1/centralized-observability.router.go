/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts the two read routes behind RBAC (resource "observability", action read), the kill switch and the method check.
 2. Invariants:
    - Order of answers: 401 and 403 from RBAC, then 405 for a non-GET method, then 503 when the kill switch is off.
    - Fails closed: without an RBAC middleware every route answers 503.
    - KernelRoutes returns the same guarded handlers that RegisterRoutes mounts.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"net/http"
	"slices"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const (
	RouteLogs  = constants.EndpointObservabilityLogs
	RouteTrace = constants.EndpointObservabilityTrace
)

type ObservabilityRouter struct {
	handler *ObservabilityHandler
	rbac    *middleware.RBACMiddleware
	kill    *contracts.KillSwitch
	mesh    *MeshObservabilityHandler
}

func NewObservabilityRouter(mesh *MeshObservabilityHandler, rbac *middleware.RBACMiddleware, kill *contracts.KillSwitch) *ObservabilityRouter {
	return &ObservabilityRouter{handler: mesh.base, mesh: mesh, rbac: rbac, kill: kill}
}

func (r *ObservabilityRouter) gated(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
			return
		}
		if !r.kill.Enabled() {
			middleware.WriteApplicationProblem(w, req, sharedErrors.NewDownstreamUnavailableError(contracts.MsgSwitchedOff))
			return
		}
		next(w, req)
	}
}

func (r *ObservabilityRouter) guard(next http.HandlerFunc) http.HandlerFunc {
	if r.rbac == nil {
		return func(w http.ResponseWriter, req *http.Request) {
			middleware.WriteProblem(w, req, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", contracts.MsgAuthzUnavailable)
		}
	}
	return r.rbac.RequirePermission(authz.ResourceObservability, authz.ActionRead, r.gated(next))
}

func (r *ObservabilityRouter) RegisterRoutes(mux *http.ServeMux) {
	for _, route := range r.KernelRoutes() {
		mux.Handle(route.Pattern, route.Handler.(http.Handler))
	}
}

func (r *ObservabilityRouter) KernelRoutes() []kernel.Route {
	return append(r.meshRoutes(), []kernel.Route{
		{Method: http.MethodGet, Pattern: RouteLogs, Handler: r.guard(r.handler.HandleSearchLogs)},
		{Method: http.MethodGet, Pattern: RouteTrace, Handler: r.guard(r.handler.HandleGetTrace)},
		{Method: http.MethodGet, Pattern: constants.EndpointAppHealth, Handler: r.guard(instrument.TracedHandler(spanPrefix+"get_app_health.handler", r.handler.HandleGetAppHealth))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppMetrics, Handler: r.guard(instrument.TracedHandler(spanPrefix+"get_app_metrics.handler", r.handler.HandleGetAppMetrics))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppLogs, Handler: r.guard(instrument.TracedHandler(spanPrefix+"get_app_logs.handler", r.handler.HandleGetAppLogs))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppAlerts, Handler: r.guard(instrument.TracedHandler(spanPrefix+"list_app_alerts.handler", r.handler.HandleListAppAlerts))},
		{Method: http.MethodGet, Pattern: constants.EndpointDockerHostMetrics, Handler: r.guard(instrument.TracedHandler(spanPrefix+"get_docker_host_metrics.handler", r.handler.HandleGetDockerHostMetrics))},
	}...)
}

type opsRoute struct {
	method  string
	pattern string
	action  authz.Action
	handler http.HandlerFunc
	query   []string
}

func (m *MonitoringRouter) RegisterOperationsRoutes(mux *http.ServeMux, h *OperationsHandler) {
	h.tenantAdmin = func(ctx context.Context) bool {
		return m.rbac != nil && m.rbac.Allows(ctx, middleware.GetSubjectFromContext(ctx), authz.ResourceAuth, authz.ActionWrite)
	}
	mux.HandleFunc(http.MethodGet+" "+contracts.RouteSharedStatus, func(w http.ResponseWriter, r *http.Request) {
		if !m.kill.Enabled() {
			monitoringUnavailable(w, r)
			return
		}
		h.sharedStatus(w, r)
	})
	for _, route := range h.routes() {
		key := route.method + " " + route.pattern
		monitoringQueryNames[key] = route.query
		m.mount(mux, key, route.method, route.action, route.handler)
	}
}

func opsAct(status int, run func(ctx context.Context, tenantID, actorID, id string) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		opsReply(w, r, status, func(ctx context.Context, tenantID, actorID string) (any, error) {
			return run(ctx, tenantID, actorID, r.PathValue("id"))
		})
	}
}

func opsMatched[T any](run func(ctx context.Context, r *http.Request, tenantID, actorID, etag string, in T) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		etag, ok := opsETag(w, r)
		if !ok {
			return
		}
		opsBody(http.StatusOK, func(ctx context.Context, r *http.Request, tenantID, actorID string, in T) (any, error) {
			return run(ctx, r, tenantID, actorID, etag, in)
		})(w, r)
	}
}

func (h *OperationsHandler) routes() []opsRoute {
	return slices.Concat(h.logRoutes(), h.checkRoutes(), h.healthRoutes(), h.investigationRoutes(), h.dashboardRoutes(), h.ruleRoutes(), h.overviewRoutes(), h.uptimeRoutes(), h.extraRoutes(), h.tenantSettingsRoutes())
}

func (h *OperationsHandler) logRoutes() []opsRoute {
	const get, post, patch, del = http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete
	read := authz.ActionRead
	write := authz.ActionUpdate
	page := []string{"limit", "cursor"}
	svc := h.svc
	return []opsRoute{
		{get, contracts.RouteOpsLogTail, read, h.tail, []string{"query"}},
		{get, contracts.RouteOpsLogSources, read, h.list(contracts.KindLogSource), page},
		{post, contracts.RouteOpsLogSources, write, opsBody(http.StatusCreated, func(ctx context.Context, _ *http.Request, t, a string, in contracts.LogSourceSpec) (any, error) {
			return svc.CreateLogSource(ctx, t, a, in)
		}), nil},
		{get, contracts.RouteOpsLogSource, read, h.get(contracts.KindLogSource), nil},
		{patch, contracts.RouteOpsLogSource, write, opsPatch(func(ctx context.Context, r *http.Request, t, a string, v int64, in contracts.LogSourcePatch) (any, error) {
			return svc.PatchLogSource(ctx, service.Actor{TenantID: t, ActorID: a}, r.PathValue("id"), v, in)
		}), nil},
		{del, contracts.RouteOpsLogSource, write, h.remove(contracts.KindLogSource), nil},
	}
}

func (h *OperationsHandler) checkRoutes() []opsRoute {
	const get, post, patch = http.MethodGet, http.MethodPost, http.MethodPatch
	read := authz.ActionRead
	write := authz.ActionUpdate
	page := []string{"limit", "cursor"}
	svc := h.svc
	return []opsRoute{
		{get, contracts.RouteOpsChecks, read, h.list(contracts.KindHealthCheck), page},
		{post, contracts.RouteOpsChecks, write, opsBody(http.StatusCreated, func(ctx context.Context, _ *http.Request, t, a string, in contracts.HealthCheckSpec) (any, error) {
			return svc.CreateCheck(ctx, t, a, in)
		}), nil},
		{post, contracts.RouteTelemetryNetworkProbes, write, opsBody(http.StatusCreated, func(ctx context.Context, _ *http.Request, t, a string, in contracts.HealthCheckSpec) (any, error) {
			return svc.CreateCheck(ctx, t, a, in)
		}), nil},
		{get, contracts.RouteOpsCheck, read, h.get(contracts.KindHealthCheck), nil},
		{patch, contracts.RouteOpsCheck, write, opsPatch(func(ctx context.Context, r *http.Request, t, a string, v int64, in contracts.HealthCheckPatch) (any, error) {
			return svc.PatchCheck(ctx, service.Actor{TenantID: t, ActorID: a}, r.PathValue("id"), v, in)
		}), nil},
		{get, contracts.RouteOpsCheckResults, read, h.results, page},
	}
}

func (h *OperationsHandler) healthRoutes() []opsRoute {
	const get = http.MethodGet
	read := authz.ActionRead
	svc := h.svc
	return []opsRoute{
		{get, contracts.RouteOpsServerHealth, read, opsRead(func(ctx context.Context, t, id string) (any, error) { return svc.ServerHealth(ctx, t, id) }), nil},
		{get, contracts.RouteOpsServiceHealth, read, opsRead(func(ctx context.Context, t, id string) (any, error) { return svc.ServiceHealth(ctx, t, id) }), nil},
		{get, contracts.RouteOpsDependencyHealth, read, opsRead(func(ctx context.Context, t, id string) (any, error) { return svc.DependencyHealth(ctx, t, id) }), nil},
		{get, contracts.RouteOpsMetricCoverage, read, opsRead(func(ctx context.Context, t, _ string) (any, error) { return svc.MetricCoverage(ctx, t) }), nil},
		{get, contracts.RouteOpsCoverage, read, opsRead(func(ctx context.Context, t, _ string) (any, error) { return svc.Coverage(ctx, t) }), nil},
		{get, contracts.RouteOpsServerCoverage, read, opsRead(func(ctx context.Context, t, id string) (any, error) { return svc.ServerCoverage(ctx, t, id) }), nil},
		{get, contracts.RouteOpsRecommendations, read, opsRead(func(ctx context.Context, t, _ string) (any, error) { return svc.Recommendations(ctx, t) }), nil},
	}
}

func (h *OperationsHandler) investigationRoutes() []opsRoute {
	const get, post = http.MethodGet, http.MethodPost
	read := authz.ActionRead
	write := authz.ActionUpdate
	page := []string{"limit", "cursor"}
	svc := h.svc
	return []opsRoute{
		{post, contracts.RouteOpsInvestigate, write, opsBody(http.StatusAccepted, func(ctx context.Context, _ *http.Request, t, a string, in contracts.InvestigationSpec) (any, error) {
			return svc.Investigate(ctx, t, a, in)
		}), nil},
		{get, contracts.RouteOpsInvestigations, read, h.list(contracts.KindInvestigation), page},
		{get, contracts.RouteOpsInvestigation, read, h.get(contracts.KindInvestigation), nil},
		{get, contracts.RouteOpsEvidence, read, investigationPart(h, func(e contracts.Evidence) string { return e.ID },
			func(s contracts.InvestigationStatus) []contracts.Evidence { return s.Evidence }), page},
		{get, contracts.RouteOpsTimeline, read, investigationPart(h, func(e contracts.Evidence) string { return e.OccurredAt.Format(time.RFC3339Nano) + e.ID },
			func(s contracts.InvestigationStatus) []contracts.Evidence {
				return slices.DeleteFunc(s.Evidence, func(e contracts.Evidence) bool { return !e.Available })
			}), page},
		{get, contracts.RouteOpsAdvice, read, investigationPart(h, func(a contracts.Recommendation) string { return a.Code },
			func(s contracts.InvestigationStatus) []contracts.Recommendation { return s.Recommendations }), page},
		{post, contracts.RouteOpsFeedback, write, opsBody(http.StatusOK, func(ctx context.Context, r *http.Request, t, a string, in contracts.FeedbackRequest) (any, error) {
			return svc.Feedback(ctx, t, a, r.PathValue("id"), in)
		}), nil},
		{post, contracts.RouteOpsRecheck, write, opsAct(http.StatusAccepted, func(ctx context.Context, t, a, id string) (any, error) { return svc.Recheck(ctx, t, a, id) }), nil},
		{get, contracts.RouteOpsRootCauses, read, h.rootCauses, page},
		{get, contracts.RouteOpsImpact, read, opsRead(func(ctx context.Context, t, id string) (any, error) { return svc.Impact(ctx, t, id) }), nil},
	}
}

func (h *OperationsHandler) dashboardRoutes() []opsRoute {
	const post, patch, del = http.MethodPost, http.MethodPatch, http.MethodDelete
	read := authz.ActionRead
	write := authz.ActionUpdate
	svc := h.svc
	return []opsRoute{
		{post, contracts.RouteOpsDashboards, write, opsBody(http.StatusCreated, func(ctx context.Context, _ *http.Request, t, a string, in contracts.GrafanaDashboardRequest) (any, error) {
			return svc.CreateDashboard(ctx, t, a, in)
		}), nil},
		{post, contracts.RouteOpsDashboardCheck, read, opsBody(http.StatusOK, func(_ context.Context, _ *http.Request, _, _ string, in contracts.GrafanaDashboardRequest) (any, error) {
			return map[string]bool{"valid": true}, service.CheckDashboard(in)
		}), nil},
		{patch, contracts.RouteOpsDashboard, write, opsMatched(func(ctx context.Context, r *http.Request, t, a, etag string, in contracts.GrafanaDashboardRequest) (any, error) {
			return svc.PatchDashboard(ctx, service.Actor{TenantID: t, ActorID: a}, r.PathValue("id"), etag, in)
		}), nil},
		{post, contracts.RouteOpsDashboardPlan, write, opsAct(http.StatusOK, func(ctx context.Context, t, a, id string) (any, error) { return svc.PlanDashboardDelete(ctx, t, a, id) }), nil},
		{del, contracts.RouteOpsDashboard, write, h.dashboardDelete, []string{"planId"}},
		{post, contracts.RouteOpsDashboardCopy, write, opsBody(http.StatusCreated, func(ctx context.Context, r *http.Request, t, a string, in contracts.DuplicateRequest) (any, error) {
			return svc.DuplicateDashboard(ctx, t, a, r.PathValue("id"), in.Title)
		}), nil},
	}
}

func (h *OperationsHandler) ruleRoutes() []opsRoute {
	const get, post, patch, del = http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete
	read := authz.ActionRead
	write := authz.ActionUpdate
	svc := h.svc
	return []opsRoute{
		{get, contracts.RouteOpsRule, read, h.rule, nil},
		{post, contracts.RouteOpsRules, write, opsBody(http.StatusCreated, func(ctx context.Context, _ *http.Request, t, a string, in contracts.AlertRuleRequest) (any, error) {
			return svc.CreateAlertRule(ctx, t, a, in)
		}), nil},
		{post, contracts.RouteOpsRuleCheck, read, opsBody(http.StatusOK, func(_ context.Context, _ *http.Request, _, _ string, in contracts.AlertRuleRequest) (any, error) {
			return map[string]bool{"valid": true}, service.CheckAlertRule(in)
		}), nil},
		{patch, contracts.RouteOpsRule, write, opsMatched(func(ctx context.Context, r *http.Request, t, a, etag string, in contracts.AlertRuleRequest) (any, error) {
			return svc.PatchAlertRule(ctx, service.Actor{TenantID: t, ActorID: a}, r.PathValue("id"), etag, in)
		}), nil},
		{post, contracts.RouteOpsRulePlan, write, opsAct(http.StatusOK, func(ctx context.Context, t, a, id string) (any, error) { return svc.PlanRuleDelete(ctx, t, a, id) }), nil},
		{del, contracts.RouteOpsRule, write, h.ruleDelete, []string{"planId"}},
		{patch, contracts.RouteTelemetryRetention, write, opsBody(http.StatusAccepted, func(ctx context.Context, _ *http.Request, t, a string, in contracts.RetentionRequest) (any, error) {
			return svc.PlanRetention(ctx, t, a, in)
		}), nil},
	}
}
