/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT REST ROUTER (V.3 role 01, G-05, G-06)

 1. Role:
    - Registers /api/v1/slo-management/* REST endpoints on http.ServeMux.
    - Binds RBACMiddleware (authz.ResourceInfrastructure) per HTTP method (ActionRead / ActionWrite / ActionUpdate)
    and IdempotencyMiddleware (WrapRequired) on all mutating POST endpoints.
 2. Invariants:
    - Zero inline comments below package; <= 30 non-blank lines and <= 5 params per function.
*/
package restv1

import (
	"net/http"
	"strings"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type SLOManagementRouter struct {
	handler     *SLOManagementHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewSLOManagementRouter(
	h *SLOManagementHandler,
	rbacMW *middleware.RBACMiddleware,
	idempMW *middleware.IdempotencyMiddleware,
) *SLOManagementRouter {
	return &SLOManagementRouter{handler: h, rbacMiddle: rbacMW, idempMiddle: idempMW}
}

func (r *SLOManagementRouter) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(contracts.RouteSLODefinitions, r.buildSLOCollectionHandler())
	mux.HandleFunc(contracts.RouteSLODefinitionsPrefix, r.withBudgetSummary(r.buildSLOSubresourceHandler()))
	mux.HandleFunc(contracts.RouteBudgetGate, r.withRBAC(authz.ActionRead, r.buildBudgetGateReadHandler()))
	mux.HandleFunc(contracts.RouteBudgetGateEnforce, r.withRBAC(authz.ActionWrite, r.wrapIdem(contracts.RouteBudgetGateEnforce, r.buildBudgetGateEnforceHandler())))
	mux.HandleFunc(contracts.RouteOverrides, r.withRBAC(authz.ActionWrite, r.wrapIdem(contracts.RouteOverrides, r.buildOverridesHandler())))
	mux.HandleFunc(contracts.RouteOverridesPrefix, r.withRBAC(authz.ActionUpdate, r.wrapIdem(contracts.RouteOverridesPrefix+":revoke", r.buildOverrideSubresourceHandler())))
	mux.HandleFunc(contracts.RouteScorecards, r.buildScorecardsHandler())
}

func (r *SLOManagementRouter) wrapIdem(routeTpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(routeTpl, next)
}

func (r *SLOManagementRouter) withRBAC(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, next)
}

func (r *SLOManagementRouter) buildSLOCollectionHandler() http.HandlerFunc {
	readH := r.withRBAC(authz.ActionRead, r.handler.ListSLOs)
	writeH := r.withRBAC(authz.ActionWrite, r.wrapIdem(contracts.RouteSLODefinitions, r.handler.CreateSLO))
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			readH(w, req)
		case http.MethodPost:
			writeH(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *SLOManagementRouter) withBudgetSummary(next http.HandlerFunc) http.HandlerFunc {
	summary := r.withRBAC(authz.ActionRead, r.handler.SLOBudgetSummary)
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet && strings.HasSuffix(req.URL.Path, contracts.SuffixBudgetSummary) {
			summary(w, req)
			return
		}
		next(w, req)
	}
}

func (r *SLOManagementRouter) buildSLOSubresourceHandler() http.HandlerFunc {
	getH := r.withRBAC(authz.ActionRead, r.handler.GetSLO)
	crdH := r.withRBAC(authz.ActionRead, r.handler.ExportSLOCRD)
	lifeH := r.withRBAC(authz.ActionUpdate, r.wrapIdem(contracts.RouteSLODefinitionsPrefix+":lifecycle", r.handler.TransitionSLOLifecycle))
	evalH := r.withRBAC(authz.ActionWrite, r.wrapIdem(contracts.RouteSLODefinitionsPrefix+":evaluate", r.handler.EvaluateSLO))
	historyH := r.withRBAC(authz.ActionRead, r.handler.SLOHistory)
	budgetH := r.withRBAC(authz.ActionRead, r.handler.SLOErrorBudget)
	patchH := r.withRBAC(authz.ActionUpdate, r.wrapIdem(contracts.RouteSLODefinitionsPrefix+":patch", r.handler.PatchSLO))
	return func(w http.ResponseWriter, req *http.Request) {
		tail := strings.TrimPrefix(req.URL.Path, contracts.RouteSLODefinitionsPrefix)
		switch {
		case req.Method == http.MethodPatch && !strings.ContainsAny(tail, ":/"):
			patchH(w, req)
		case req.Method == http.MethodGet && strings.HasSuffix(tail, suffixHistory):
			historyH(w, req)
		case req.Method == http.MethodGet && strings.HasSuffix(tail, suffixErrorBudget):
			budgetH(w, req)
		case req.Method == http.MethodGet && strings.HasSuffix(tail, ":crd"):
			crdH(w, req)
		case req.Method == http.MethodGet && !strings.Contains(tail, ":"):
			getH(w, req)
		case req.Method == http.MethodPost && strings.HasSuffix(tail, ":lifecycle"):
			lifeH(w, req)
		case req.Method == http.MethodPost && strings.HasSuffix(tail, ":evaluate"):
			evalH(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost, http.MethodPatch)
		}
	}
}

func (r *SLOManagementRouter) buildBudgetGateReadHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.CheckBudgetGate(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	}
}

func (r *SLOManagementRouter) buildBudgetGateEnforceHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			r.handler.EnforceBudgetGate(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	}
}

func (r *SLOManagementRouter) buildOverridesHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			r.handler.CreateOverride(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	}
}

func (r *SLOManagementRouter) buildOverrideSubresourceHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		tail := strings.TrimPrefix(req.URL.Path, contracts.RouteOverridesPrefix)
		if req.Method == http.MethodPost && strings.HasSuffix(tail, ":revoke") {
			r.handler.RevokeOverride(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	}
}

func (r *SLOManagementRouter) buildScorecardsHandler() http.HandlerFunc {
	readH := r.withRBAC(authz.ActionRead, r.handler.ListScorecards)
	writeH := r.withRBAC(authz.ActionWrite, r.wrapIdem(contracts.RouteScorecards, r.handler.GenerateScorecard))
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			readH(w, req)
		case http.MethodPost:
			writeH(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}
