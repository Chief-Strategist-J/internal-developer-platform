/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts cluster and cloud resource offering HTTP endpoints under self-service-provisioning.
 2. Invariants:
    - Zero inline comments; enforces RBAC middleware when wired.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type SelfServiceProvisioningRouter struct {
	handler     *SelfServiceProvisioningHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewSelfServiceProvisioningRouter(handler *SelfServiceProvisioningHandler, rbacM *middleware.RBACMiddleware, idempM *middleware.IdempotencyMiddleware) *SelfServiceProvisioningRouter {
	return &SelfServiceProvisioningRouter{
		handler:     handler,
		rbacMiddle:  rbacM,
		idempMiddle: idempM,
	}
}

func methodOnlyHandler(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == method {
			next(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, method)
	}
}

func (r *SelfServiceProvisioningRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, next)
}

func (r *SelfServiceProvisioningRouter) wrapIdemp(pattern string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(pattern, next)
}

func (r *SelfServiceProvisioningRouter) RegisterRoutes(mux *http.ServeMux) {
	readCluster := r.guard(authz.ActionRead, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.handler.GetCluster))
	writeCluster := r.guard(authz.ActionWrite, r.wrapIdemp(constants.EndpointClusters, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.handler.ProvisionCluster)))
	mux.HandleFunc(constants.EndpointClusters, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			readCluster(w, req)
		case http.MethodPost:
			writeCluster(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	readGCP := r.guard(authz.ActionRead, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.handler.GetGCPConnection))
	writeGCP := r.guard(authz.ActionWrite, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.handler.PutGCPConnection))
	mux.HandleFunc(constants.EndpointClustersGCPConnection, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			readGCP(w, req)
		case http.MethodPut:
			writeGCP(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPut)
		}
	})
	mux.HandleFunc(constants.EndpointClustersPosture, r.guard(authz.ActionRead, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, methodOnlyHandler(http.MethodGet, r.handler.ValidatePosture))))
	mux.HandleFunc(constants.EndpointCloudResources, r.guard(authz.ActionWrite, r.wrapIdemp(constants.EndpointCloudResources, methodOnlyHandler(http.MethodPost, r.handler.ProvisionResource))))
	mux.HandleFunc(constants.EndpointCloudResourcesReconcile, r.guard(authz.ActionWrite, r.wrapIdemp(constants.EndpointCloudResourcesReconcile, methodOnlyHandler(http.MethodPost, r.handler.ReconcileLedger))))
}
