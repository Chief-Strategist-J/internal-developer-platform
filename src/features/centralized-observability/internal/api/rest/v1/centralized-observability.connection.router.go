/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MONITORING CONNECTIONS ROUTES (V.3 role 01)

  - GET needs observability:read, PUT observability:update, DELETE observability:delete.
  - Same order of answers as the observability routes; without RBAC every route answers 503.
  - PUT and DELETE replay a repeated Idempotency-Key; the key stays optional on them.
  - Zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type ConnectionRouter struct {
	handler *ConnectionHandler
	rbac    *middleware.RBACMiddleware
	idemp   *middleware.IdempotencyMiddleware
	kill    *contracts.KillSwitch
}

func NewConnectionRouter(handler *ConnectionHandler, rbac *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware, kill *contracts.KillSwitch) *ConnectionRouter {
	return &ConnectionRouter{handler: handler, rbac: rbac, idemp: idemp, kill: kill}
}

func (r *ConnectionRouter) guard(action authz.Action, name string, next http.HandlerFunc) http.HandlerFunc {
	if r.rbac == nil {
		return func(w http.ResponseWriter, req *http.Request) {
			middleware.WriteProblem(w, req, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", contracts.MsgAuthzUnavailable)
		}
	}
	traced := instrument.TracedHandler(spanPrefix+name+".handler", next)
	if r.idemp != nil && action != authz.ActionRead {
		traced = r.idemp.Wrap(traced)
	}
	return r.rbac.RequirePermission(authz.ResourceObservability, action, func(w http.ResponseWriter, req *http.Request) {
		if !r.kill.Enabled() {
			middleware.WriteApplicationProblem(w, req, sharedErrors.NewDownstreamUnavailableError(contracts.MsgSwitchedOff))
			return
		}
		traced(w, req)
	})
}

func (r *ConnectionRouter) mount(mux *http.ServeMux, path string, methods map[string]http.HandlerFunc, allowed ...string) {
	mux.HandleFunc(path, func(w http.ResponseWriter, req *http.Request) {
		if next, ok := methods[req.Method]; ok {
			next(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, allowed...)
	})
}

func (r *ConnectionRouter) RegisterRoutes(mux *http.ServeMux) {
	r.mount(mux, contracts.PathConnections, map[string]http.HandlerFunc{
		http.MethodGet: r.guard(authz.ActionRead, "list_connections", r.handler.HandleList),
	}, http.MethodGet)
	r.mount(mux, contracts.PathConnectionByID, map[string]http.HandlerFunc{
		http.MethodPut:    r.guard(authz.ActionUpdate, "save_connection", r.handler.HandleSave),
		http.MethodDelete: r.guard(authz.ActionDelete, "delete_connection", r.handler.HandleDelete),
	}, http.MethodPut, http.MethodDelete)
}
