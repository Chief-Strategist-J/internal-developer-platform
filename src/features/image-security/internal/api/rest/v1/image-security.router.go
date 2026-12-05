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

func (r *ImageSecurityRouter) wrapUnsafe(routeTpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(routeTpl, next)
}

func (r *ImageSecurityRouter) RegisterRoutes(mux *http.ServeMux) {
	assess := r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityAssess, r.handler.HandleAssessScan))
	assessSelfHosted := r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityAssessSelfHosted, r.handler.HandleAssessSelfHosted))
	assessCloudGCP := r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityAssessCloudGCP, r.handler.HandleAssessCloudGCP))
	backends := r.guard(authz.ActionRead, r.handler.HandleBackends)
	waiver := r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityWaivers, r.handler.HandleCreateWaiver))
	invRead := r.guard(authz.ActionRead, r.handler.HandleInventory)
	invWrite := r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityInventory, r.handler.HandleInventory))
	invByDigest := r.guard(authz.ActionRead, r.handler.HandleInventoryByDigest)
	vexRead := r.guard(authz.ActionRead, r.handler.HandleVEX)
	vexWrite := r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityVEX, r.handler.HandleVEX))
	quarantine := r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityQuarantine, r.handler.HandleQuarantine))
	rescan := r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityTriggerRescan, r.handler.HandleTriggerRescan))

	mux.HandleFunc(constants.EndpointImageSecurityAssess, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
			return
		}
		assess(w, req)
	})
	mux.HandleFunc(constants.EndpointImageSecurityWaivers, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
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
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	})
	mux.HandleFunc(constants.EndpointImageSecurityInventoryByDigest, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
			return
		}
		invByDigest(w, req)
	})
	mux.HandleFunc(constants.EndpointImageSecurityVEX, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			vexRead(w, req)
			return
		}
		if req.Method == http.MethodPost {
			vexWrite(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	})
	mux.HandleFunc(constants.EndpointImageSecurityQuarantine, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
			return
		}
		quarantine(w, req)
	})
	mux.HandleFunc(constants.EndpointImageSecurityTriggerRescan, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
			return
		}
		rescan(w, req)
	})
	mux.HandleFunc(constants.EndpointImageSecurityAssessSelfHosted, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
			return
		}
		assessSelfHosted(w, req)
	})
	mux.HandleFunc(constants.EndpointImageSecurityAssessCloudGCP, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
			return
		}
		assessCloudGCP(w, req)
	})
	mux.HandleFunc(constants.EndpointImageSecurityBackends, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
			return
		}
		backends(w, req)
	})
}

func (r *ImageSecurityRouter) KernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointImageSecurityAssess, Handler: http.HandlerFunc(r.handler.HandleAssessScan)},
		{Method: http.MethodPost, Pattern: constants.EndpointImageSecurityAssessSelfHosted, Handler: http.HandlerFunc(r.handler.HandleAssessSelfHosted)},
		{Method: http.MethodPost, Pattern: constants.EndpointImageSecurityAssessCloudGCP, Handler: http.HandlerFunc(r.handler.HandleAssessCloudGCP)},
		{Method: http.MethodGet, Pattern: constants.EndpointImageSecurityBackends, Handler: http.HandlerFunc(r.handler.HandleBackends)},
		{Method: http.MethodPost, Pattern: constants.EndpointImageSecurityWaivers, Handler: http.HandlerFunc(r.handler.HandleCreateWaiver)},
		{Method: http.MethodGet, Pattern: constants.EndpointImageSecurityInventory, Handler: http.HandlerFunc(r.handler.HandleInventory)},
		{Method: http.MethodPost, Pattern: constants.EndpointImageSecurityInventory, Handler: http.HandlerFunc(r.handler.HandleInventory)},
		{Method: http.MethodGet, Pattern: constants.EndpointImageSecurityInventoryByDigest, Handler: http.HandlerFunc(r.handler.HandleInventoryByDigest)},
		{Method: http.MethodGet, Pattern: constants.EndpointImageSecurityVEX, Handler: http.HandlerFunc(r.handler.HandleVEX)},
		{Method: http.MethodPost, Pattern: constants.EndpointImageSecurityVEX, Handler: http.HandlerFunc(r.handler.HandleVEX)},
		{Method: http.MethodPost, Pattern: constants.EndpointImageSecurityQuarantine, Handler: http.HandlerFunc(r.handler.HandleQuarantine)},
		{Method: http.MethodPost, Pattern: constants.EndpointImageSecurityTriggerRescan, Handler: http.HandlerFunc(r.handler.HandleTriggerRescan)},
	}
}
