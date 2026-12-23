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

func allowSingleMethod(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != method {
			middleware.WriteMethodNotAllowed(w, req, method)
			return
		}
		next(w, req)
	}
}

func allowReadWrite(readFn, writeFn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			readFn(w, req)
			return
		}
		if req.Method == http.MethodPost {
			writeFn(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	}
}

func (r *ImageSecurityRouter) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointImageSecurityAssess, allowSingleMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityAssess, r.handler.HandleAssessScan))))
	mux.HandleFunc(constants.EndpointImageSecurityAssessSelfHosted, allowSingleMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityAssessSelfHosted, r.handler.HandleAssessSelfHosted))))
	mux.HandleFunc(constants.EndpointImageSecurityAssessCloudGCP, allowSingleMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityAssessCloudGCP, r.handler.HandleAssessCloudGCP))))
	mux.HandleFunc(constants.EndpointImageSecurityBackends, allowSingleMethod(http.MethodGet, r.guard(authz.ActionRead, r.handler.HandleBackends)))
	mux.HandleFunc(constants.EndpointImageSecurityWaivers, allowSingleMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityWaivers, r.handler.HandleCreateWaiver))))
	mux.HandleFunc(constants.EndpointImageSecurityInventory, allowReadWrite(r.guard(authz.ActionRead, r.handler.HandleInventory), r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityInventory, r.handler.HandleInventory))))
	mux.HandleFunc(constants.EndpointImageSecurityInventoryByDigest, allowSingleMethod(http.MethodGet, r.guard(authz.ActionRead, r.handler.HandleInventoryByDigest)))
	mux.HandleFunc(constants.EndpointImageSecurityVEX, allowReadWrite(r.guard(authz.ActionRead, r.handler.HandleVEX), r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityVEX, r.handler.HandleVEX))))
	mux.HandleFunc(constants.EndpointImageSecurityQuarantine, allowSingleMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityQuarantine, r.handler.HandleQuarantine))))
	mux.HandleFunc(constants.EndpointImageSecurityTriggerRescan, allowSingleMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointImageSecurityTriggerRescan, r.handler.HandleTriggerRescan))))
	r.registerRegistryRoutes(mux)
}

func (r *ImageSecurityRouter) registerRegistryRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointRegistries, r.registriesCollectionHandler())
	mux.HandleFunc(constants.EndpointRegistryByID, r.registryItemHandler())
	mux.HandleFunc(constants.EndpointRegistryTest, allowSingleMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointRegistryTest, r.handler.HandleTestRegistry))))
	mux.HandleFunc(constants.EndpointImages, allowSingleMethod(http.MethodGet, r.guard(authz.ActionRead, r.handler.HandleListImages)))
	mux.HandleFunc(constants.EndpointImageByID, allowSingleMethod(http.MethodGet, r.guard(authz.ActionRead, r.handler.HandleGetImage)))
}

func (r *ImageSecurityRouter) registriesCollectionHandler() http.HandlerFunc {
	return allowReadWrite(
		r.guard(authz.ActionRead, r.handler.HandleListRegistries),
		r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointRegistries, r.handler.HandleCreateRegistry)),
	)
}

func (r *ImageSecurityRouter) registryItemHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			r.guard(authz.ActionRead, r.handler.HandleGetRegistry)(w, req)
		case http.MethodPatch:
			r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointRegistryByID, r.handler.HandleUpdateRegistry))(w, req)
		case http.MethodDelete:
			r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointRegistryByID, r.handler.HandleDeleteRegistry))(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPatch, http.MethodDelete)
		}
	}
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
		{Method: http.MethodPost, Pattern: constants.EndpointRegistries, Handler: http.HandlerFunc(r.handler.HandleCreateRegistry)},
		{Method: http.MethodGet, Pattern: constants.EndpointRegistries, Handler: http.HandlerFunc(r.handler.HandleListRegistries)},
		{Method: http.MethodGet, Pattern: constants.EndpointRegistryByID, Handler: http.HandlerFunc(r.handler.HandleGetRegistry)},
		{Method: http.MethodPatch, Pattern: constants.EndpointRegistryByID, Handler: http.HandlerFunc(r.handler.HandleUpdateRegistry)},
		{Method: http.MethodDelete, Pattern: constants.EndpointRegistryByID, Handler: http.HandlerFunc(r.handler.HandleDeleteRegistry)},
		{Method: http.MethodPost, Pattern: constants.EndpointRegistryTest, Handler: http.HandlerFunc(r.handler.HandleTestRegistry)},
		{Method: http.MethodGet, Pattern: constants.EndpointImages, Handler: http.HandlerFunc(r.handler.HandleListImages)},
		{Method: http.MethodGet, Pattern: constants.EndpointImageByID, Handler: http.HandlerFunc(r.handler.HandleGetImage)},
	}
}
