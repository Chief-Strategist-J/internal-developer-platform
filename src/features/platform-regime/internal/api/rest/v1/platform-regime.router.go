/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM REGIME REST ROUTER

1. Routing Flow Execution:
  - Registers declarative endpoints for Platform Regime API.
  - Binds /api/v1/regimes (POST) and /api/v1/regimes/active (GET).
  - Enforces RBAC permissions via RequirePermission: ResourceInfrastructure ActionWrite for register, ActionRead for active.
  - Zero inline comments inside function bodies.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type PlatformRegimeRouter struct {
	handler     *PlatformRegimeHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewPlatformRegimeRouter(h *PlatformRegimeHandler, m *middleware.RBACMiddleware) *PlatformRegimeRouter {
	return NewPlatformRegimeRouterWithIdempotency(h, m, nil)
}

func NewPlatformRegimeRouterWithIdempotency(h *PlatformRegimeHandler, m *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *PlatformRegimeRouter {
	return &PlatformRegimeRouter{
		handler:     h,
		rbacMiddle:  m,
		idempMiddle: idemp,
	}
}

func (r *PlatformRegimeRouter) RegisterRoutes(mux *http.ServeMux) {
	regimeHandler := r.buildRegimeHandler()
	if r.idempMiddle != nil {
		regimeHandler = r.idempMiddle.WrapRequired(constants.EndpointRegimes, regimeHandler)
	}
	activeHandler := r.buildActiveRegimeHandler()

	if r.rbacMiddle != nil {
		mux.HandleFunc(constants.EndpointRegimes, r.rbacMiddle.RequirePermission(
			authz.ResourceInfrastructure,
			authz.ActionWrite,
			regimeHandler,
		))
		mux.HandleFunc(constants.EndpointRegimesActive, r.rbacMiddle.RequirePermission(
			authz.ResourceInfrastructure,
			authz.ActionRead,
			activeHandler,
		))
		return
	}

	mux.HandleFunc(constants.EndpointRegimes, regimeHandler)
	mux.HandleFunc(constants.EndpointRegimesActive, activeHandler)
}

func (r *PlatformRegimeRouter) buildRegimeHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			r.handler.RegisterRegimePolicy(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	}
}

func (r *PlatformRegimeRouter) buildActiveRegimeHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.GetActiveRegimePolicy(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	}
}
