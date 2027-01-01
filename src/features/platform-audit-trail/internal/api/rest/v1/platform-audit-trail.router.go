/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts the query, export and summary routes (audit read) and the retention write (audit update, idempotent).
 2. Invariants:
    - Fails closed: without an RBAC middleware the route answers 503.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type AuditRouter struct {
	handler *AuditHandler
	rbac    *middleware.RBACMiddleware
	idem    *middleware.IdempotencyMiddleware
}

func NewAuditRouter(handler *AuditHandler, rbac *middleware.RBACMiddleware) *AuditRouter {
	if rbac != nil {
		handler.sensitive = func(ctx context.Context, subject *authz.SubjectContext) bool {
			return rbac.Allows(ctx, subject, authz.ResourceAudit, authz.ActionReadSensitive)
		}
	}
	return &AuditRouter{handler: handler, rbac: rbac}
}

func (r *AuditRouter) WithIdempotency(idem *middleware.IdempotencyMiddleware) *AuditRouter {
	r.idem = idem
	return r
}

func unavailable(detail string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		middleware.WriteProblem(w, req, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", detail)
	}
}

func (r *AuditRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbac == nil {
		return unavailable("authorization capability unavailable")
	}
	return r.rbac.RequirePermission(authz.ResourceAudit, action, next)
}

func (r *AuditRouter) setRetention() http.HandlerFunc {
	if r.idem == nil {
		return r.guard(authz.ActionUpdate, unavailable("idempotency capability unavailable"))
	}
	return r.guard(authz.ActionUpdate, r.idem.WrapRequired(constants.EndpointAuditRetention, r.handler.HandleSetRetention))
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

func (r *AuditRouter) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointAuditEvents, only(http.MethodGet, r.guard(authz.ActionRead, r.handler.HandleList)))
	mux.HandleFunc(constants.EndpointAuditExport, only(http.MethodGet, r.guard(authz.ActionRead, r.handler.HandleExport)))
	mux.HandleFunc(constants.EndpointAuditSummary, only(http.MethodGet, r.guard(authz.ActionRead, r.handler.HandleSummary)))
	mux.HandleFunc(constants.EndpointAuditRetention, only(http.MethodPut, r.setRetention()))
}
