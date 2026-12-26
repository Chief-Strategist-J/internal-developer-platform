/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY-AS-CODE REST INGRESS ROUTER

1. Routing Flow Execution:
  - Registers declarative endpoints for Policy-as-Code API.
  - Binds root collection endpoint /api/v1/policies (POST create, GET list).
  - Binds admission evaluation endpoint /api/v1/policies/admission/evaluate (POST).
  - Binds parameterized subresource routes /api/v1/policies/{id}, /lifecycle, and /exceptions.
  - Attaches RBAC middleware permission checks when provided.
  - Zero inline comments inside function bodies.
*/
package restv1

import (
	"net/http"
	"strings"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type PolicyAsCodeRouter struct {
	handler     *PolicyAsCodeHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewPolicyAsCodeRouter(h *PolicyAsCodeHandler, m *middleware.RBACMiddleware) *PolicyAsCodeRouter {
	return NewPolicyAsCodeRouterWithIdempotency(h, m, nil)
}

func NewPolicyAsCodeRouterWithIdempotency(h *PolicyAsCodeHandler, m *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *PolicyAsCodeRouter {
	return &PolicyAsCodeRouter{
		handler:     h,
		rbacMiddle:  m,
		idempMiddle: idemp,
	}
}

func (r *PolicyAsCodeRouter) wrapIdem(routeTpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(routeTpl, next)
}

func (r *PolicyAsCodeRouter) RegisterRoutes(mux *http.ServeMux) {
	admissionHandler := r.buildAdmissionHandler()
	if r.idempMiddle != nil {
		admissionHandler = r.idempMiddle.Wrap(admissionHandler)
	}
	r.registerRoute(mux, constants.EndpointPoliciesEvaluate, authz.ActionRead, admissionHandler)
	r.registerRoute(mux, constants.EndpointPoliciesAuditScan, authz.ActionWrite, r.wrapIdem(constants.EndpointPoliciesAuditScan, r.buildAuditScanHandler()))
	r.registerRoute(mux, constants.EndpointPoliciesReconcileExceptions, authz.ActionWrite, r.wrapIdem(constants.EndpointPoliciesReconcileExceptions, r.buildReconcileExceptionsHandler()))
	checkPlan := instrument.TracedHandler(contracts.SpanHandlerCheckTerraformPlan, r.handler.CheckTerraformPlan)
	r.registerRoute(mux, constants.EndpointTerraformPlanPolicyCheck, authz.ActionWrite, r.wrapIdem(constants.EndpointTerraformPlanPolicyCheck, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
			return
		}
		checkPlan(w, req)
	}))
	r.registerSplitRoute(mux, constants.EndpointPolicies, r.handler.ListPolicies, r.handler.CreatePolicy)
	r.registerSubresourceRoute(mux)
}

func (r *PolicyAsCodeRouter) registerSubresourceRoute(mux *http.ServeMux) {
	read := r.guard(authz.ActionRead, r.buildSubresourceGetHandler())
	create := r.guard(authz.ActionWrite, r.wrapIdem(constants.EndpointPoliciesPrefix, r.buildSubresourcePostHandler()))
	update := r.guard(authz.ActionWrite, r.wrapIdem(constants.EndpointPoliciesPrefix, r.handler.UpdatePolicy))
	mux.HandleFunc(constants.EndpointPoliciesPrefix, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			read(w, req)
		case http.MethodPost:
			create(w, req)
		case http.MethodPatch:
			update(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost, http.MethodPatch)
		}
	})
}

func (r *PolicyAsCodeRouter) KernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointPoliciesEvaluate, Handler: http.HandlerFunc(r.handler.EvaluateAdmission)},
		{Method: http.MethodPost, Pattern: constants.EndpointPoliciesAuditScan, Handler: http.HandlerFunc(r.handler.ExecuteAuditScan)},
		{Method: http.MethodPost, Pattern: constants.EndpointPoliciesReconcileExceptions, Handler: http.HandlerFunc(r.handler.ReconcileExceptions)},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformPlanPolicyCheck, Handler: http.HandlerFunc(r.handler.CheckTerraformPlan)},
		{Method: http.MethodGet, Pattern: constants.EndpointPolicies, Handler: http.HandlerFunc(r.handler.ListPolicies)},
		{Method: http.MethodPost, Pattern: constants.EndpointPolicies, Handler: http.HandlerFunc(r.handler.CreatePolicy)},
	}
}

func (r *PolicyAsCodeRouter) guard(action authz.Action, h http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle != nil {
		return r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, h)
	}
	return h
}

func (r *PolicyAsCodeRouter) registerRoute(mux *http.ServeMux, pattern string, action authz.Action, h http.HandlerFunc) {
	mux.HandleFunc(pattern, r.guard(action, h))
}

func (r *PolicyAsCodeRouter) registerSplitRoute(mux *http.ServeMux, pattern string, getH, postH http.HandlerFunc) {
	read := r.guard(authz.ActionRead, getH)
	write := r.guard(authz.ActionWrite, r.wrapIdem(pattern, postH))
	mux.HandleFunc(pattern, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			read(w, req)
		case http.MethodPost:
			write(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
}

func (r *PolicyAsCodeRouter) buildSubresourceGetHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if strings.HasSuffix(req.URL.Path, "/violations") {
			r.handler.ListViolations(w, req)
			return
		}
		r.handler.GetPolicy(w, req)
	}
}

func (r *PolicyAsCodeRouter) buildSubresourcePostHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		path := req.URL.Path
		switch {
		case strings.HasSuffix(path, "/lifecycle"):
			r.handler.TransitionLifecycle(w, req)
		case strings.HasSuffix(path, "/exceptions"):
			r.handler.RequestException(w, req)
		case strings.HasSuffix(path, "/exceptions/reconcile") || strings.HasSuffix(path, "/exceptions-reconcile"):
			r.handler.ReconcileExceptions(w, req)
		case strings.Contains(path, "/violations/") && strings.HasSuffix(path, "/resolve"):
			r.handler.ResolveViolation(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *PolicyAsCodeRouter) buildAdmissionHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			r.handler.EvaluateAdmission(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	}
}

func (r *PolicyAsCodeRouter) buildAuditScanHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			r.handler.ExecuteAuditScan(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	}
}

func (r *PolicyAsCodeRouter) buildReconcileExceptionsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			r.handler.ReconcileExceptions(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	}
}
