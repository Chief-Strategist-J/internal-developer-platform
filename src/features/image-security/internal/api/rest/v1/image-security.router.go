/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts image-security endpoints behind RBAC and idempotency middleware.
 2. Invariants:
    - Zero business logic; zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type ImageSecurityRouter struct {
	handler     *ImageSecurityHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewImageSecurityRouter(handler *ImageSecurityHandler, rbacM *middleware.RBACMiddleware, idempM *middleware.IdempotencyMiddleware) *ImageSecurityRouter {
	return &ImageSecurityRouter{handler: handler, rbacMiddle: rbacM, idempMiddle: idempM}
}

func (r *ImageSecurityRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, next)
}

func (r *ImageSecurityRouter) wrapUnsafe(next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.Wrap(next)
}

func (r *ImageSecurityRouter) RegisterRoutes(mux *http.ServeMux) {
	assess := r.guard(authz.ActionWrite, r.wrapUnsafe(r.handler.HandleAssessScan))
	waiver := r.guard(authz.ActionWrite, r.wrapUnsafe(r.handler.HandleCreateWaiver))
	invRead := r.guard(authz.ActionRead, r.handler.HandleInventory)
	invWrite := r.guard(authz.ActionWrite, r.wrapUnsafe(r.handler.HandleInventory))
	invByDigest := r.guard(authz.ActionRead, r.handler.HandleInventoryByDigest)

	mux.HandleFunc(constants.EndpointImageSecurityAssess, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		assess(w, req)
	})
	mux.HandleFunc(constants.EndpointImageSecurityWaivers, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		waiver(w, req)
	})
	mux.HandleFunc(constants.EndpointImageSecurityInventory, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			invRead(w, req)
			return
		}
		if req.Method == http.MethodPost {
			invWrite(w, req)
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	})
	mux.HandleFunc(constants.EndpointImageSecurityInventoryByDigest, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		invByDigest(w, req)
	})
}

func (r *ImageSecurityRouter) KernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointImageSecurityAssess, Handler: http.HandlerFunc(r.handler.HandleAssessScan)},
		{Method: http.MethodPost, Pattern: constants.EndpointImageSecurityWaivers, Handler: http.HandlerFunc(r.handler.HandleCreateWaiver)},
		{Method: http.MethodGet, Pattern: constants.EndpointImageSecurityInventory, Handler: http.HandlerFunc(r.handler.HandleInventory)},
		{Method: http.MethodPost, Pattern: constants.EndpointImageSecurityInventory, Handler: http.HandlerFunc(r.handler.HandleInventory)},
		{Method: http.MethodGet, Pattern: constants.EndpointImageSecurityInventoryByDigest, Handler: http.HandlerFunc(r.handler.HandleInventoryByDigest)},
	}
}
