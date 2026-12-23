/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DISASTER RECOVERY INGRESS ROUTER

1. Routing Flow Execution:
  - Registers declarative endpoints for Disaster Recovery Control API:
  - Plans: POST/GET /api/v1/dr/plans, GET /api/v1/dr/plans/{plan}, POST /api/v1/dr/plans/{plan}:checkReadiness
  - Incidents: POST /api/v1/dr/incidents:declare, POST /api/v1/dr/incidents/{incident}:approve
  - Failovers: POST /api/v1/dr/failovers, POST /api/v1/dr/failovers/{op}:approve, POST /api/v1/dr/failovers/{op}:abort
  - Failbacks: POST /api/v1/dr/failbacks
  - Datasets & Fencing: POST /api/v1/dr/datasets/{dataset}:fence, GET /api/v1/dr/datasets/{dataset}/epoch
  - Drills: POST /api/v1/dr/drills
  - Restores: POST /api/v1/dr/restores
  - Breakglass: POST /api/v1/dr/breakglass:activate
  - Attaches RBAC permission gates when middleware is provided.

2. Invariants:
  - Zero inline comments inside function bodies.
  - All paths reference system constants.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/disaster-recovery/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type DisasterRecoveryRouter struct {
	handler     *DisasterRecoveryHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewDisasterRecoveryRouter(h *DisasterRecoveryHandler, m *middleware.RBACMiddleware) *DisasterRecoveryRouter {
	return NewDisasterRecoveryRouterWithIdempotency(h, m, nil)
}

func NewDisasterRecoveryRouterWithIdempotency(h *DisasterRecoveryHandler, m *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *DisasterRecoveryRouter {
	return &DisasterRecoveryRouter{
		handler:     h,
		rbacMiddle:  m,
		idempMiddle: idemp,
	}
}

func (r *DisasterRecoveryRouter) wrapIdem(routeTpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(routeTpl, next)
}

func (r *DisasterRecoveryRouter) RegisterRoutes(mux *http.ServeMux) {
	routes := []struct {
		pattern string
		action  authz.Action
		handler http.HandlerFunc
	}{
		{constants.EndpointDRPlans, authz.ActionRead, r.wrapIdem(constants.EndpointDRPlans, instrument.TracedHandler(contracts.SpanHandlerPlans, r.handler.HandlePlans))},
		{constants.EndpointDRPlansPrefix, authz.ActionRead, r.wrapIdem(constants.EndpointDRPlansPrefix, instrument.TracedHandler(contracts.SpanHandlerSinglePlan, r.handler.HandleSinglePlan))},
		{constants.EndpointDRIncidentsDeclare, authz.ActionWrite, r.wrapIdem(constants.EndpointDRIncidentsDeclare, instrument.TracedHandler(contracts.SpanHandlerDeclareIncident, r.handler.HandleDeclareIncident))},
		{constants.EndpointDRIncidentsApprovePrefix, authz.ActionWrite, r.wrapIdem(constants.EndpointDRIncidentsApprovePrefix, instrument.TracedHandler(contracts.SpanHandlerApproveIncident, r.handler.HandleApproveIncident))},
		{constants.EndpointDRFailovers, authz.ActionWrite, r.wrapIdem(constants.EndpointDRFailovers, instrument.TracedHandler(contracts.SpanHandlerFailovers, r.handler.HandleFailovers))},
		{constants.EndpointDRFailoversPrefix, authz.ActionWrite, r.wrapIdem(constants.EndpointDRFailoversPrefix, instrument.TracedHandler(contracts.SpanHandlerSingleFailover, r.handler.HandleSingleFailover))},
		{constants.EndpointDRFailbacks, authz.ActionWrite, r.wrapIdem(constants.EndpointDRFailbacks, instrument.TracedHandler(contracts.SpanHandlerFailback, r.handler.HandleFailback))},
		{constants.EndpointDRFailbacksPrefix, authz.ActionRead, r.wrapIdem(constants.EndpointDRFailbacks, instrument.TracedHandler(contracts.SpanHandlerFailback, r.handler.HandleFailback))},
		{constants.EndpointDRDatasetsPrefix, authz.ActionWrite, r.wrapIdem(constants.EndpointDRDatasetsPrefix, instrument.TracedHandler(contracts.SpanHandlerDatasets, r.handler.HandleDatasets))},
		{constants.EndpointDRDrills, authz.ActionWrite, r.wrapIdem(constants.EndpointDRDrills, instrument.TracedHandler(contracts.SpanHandlerDrills, r.handler.HandleDrills))},
		{constants.EndpointDRDrillsPrefix, authz.ActionRead, r.wrapIdem(constants.EndpointDRDrills, instrument.TracedHandler(contracts.SpanHandlerDrills, r.handler.HandleDrills))},
		{constants.EndpointDREvidencePrefix, authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerEvidence, r.handler.HandleEvidence)},
		{constants.EndpointDRRestores, authz.ActionWrite, r.wrapIdem(constants.EndpointDRRestores, instrument.TracedHandler(contracts.SpanHandlerRestores, r.handler.HandleRestores))},
		{constants.EndpointDRRestoresPrefix, authz.ActionRead, r.wrapIdem(constants.EndpointDRRestores, instrument.TracedHandler(contracts.SpanHandlerRestores, r.handler.HandleRestores))},
		{constants.EndpointDRBreakglassActivate, authz.ActionWrite, r.wrapIdem(constants.EndpointDRBreakglassActivate, instrument.TracedHandler(contracts.SpanHandlerBreakglass, r.handler.HandleBreakglass))},
	}
	for _, rt := range routes {
		mux.HandleFunc(rt.pattern, r.guard(rt.action, rt.handler))
	}
}

func (r *DisasterRecoveryRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	declared := r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, next)
	write := r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, authz.ActionWrite, next)
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet || req.Method == http.MethodHead {
			declared(w, req)
			return
		}
		write(w, req)
	}
}
