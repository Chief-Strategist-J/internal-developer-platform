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

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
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
	r.registerRoute(mux, constants.EndpointPolicies, authz.ActionWrite, r.wrapIdem(constants.EndpointPolicies, r.buildCollectionHandler()))
	r.registerRoute(mux, constants.EndpointPoliciesPrefix, authz.ActionWrite, r.wrapIdem(constants.EndpointPoliciesPrefix, r.buildSubresourceHandler()))
}

func (r *PolicyAsCodeRouter) registerRoute(mux *http.ServeMux, pattern string, action authz.Action, h http.HandlerFunc) {
	if r.rbacMiddle != nil {
		mux.HandleFunc(pattern, r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, h))
		return
	}
	mux.HandleFunc(pattern, h)
}

func (r *PolicyAsCodeRouter) buildCollectionHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			r.handler.CreatePolicy(w, req)
		case http.MethodGet:
			r.handler.ListActivePolicies(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *PolicyAsCodeRouter) buildSubresourceHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		path := req.URL.Path
		if strings.HasSuffix(path, "/lifecycle") && (req.Method == http.MethodPost) {
			r.handler.TransitionLifecycle(w, req)
			return
		}
		if strings.HasSuffix(path, "/exceptions") && (req.Method == http.MethodPost) {
			r.handler.RequestException(w, req)
			return
		}
		if (strings.HasSuffix(path, "/exceptions/reconcile") || strings.HasSuffix(path, "/exceptions-reconcile")) && (req.Method == http.MethodPost) {
			r.handler.ReconcileExceptions(w, req)
			return
		}
		if strings.HasSuffix(path, "/violations") && (req.Method == http.MethodGet) {
			r.handler.ListViolations(w, req)
			return
		}
		if strings.Contains(path, "/violations/") && strings.HasSuffix(path, "/resolve") && (req.Method == http.MethodPost) {
			r.handler.ResolveViolation(w, req)
			return
		}
		if req.Method == http.MethodGet {
			r.handler.GetPolicy(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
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
