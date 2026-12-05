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

func (r *SelfServiceProvisioningRouter) RegisterRoutes(mux *http.ServeMux) {
	crHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			r.handler.ProvisionResource(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	})

	postureHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.ValidatePosture(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	})

	reconcileHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			r.handler.ReconcileLedger(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	})

	if r.idempMiddle != nil {
		crHandler = r.idempMiddle.WrapRequired(constants.EndpointCloudResources, crHandler)
		reconcileHandler = r.idempMiddle.WrapRequired(constants.EndpointCloudResourcesReconcile, reconcileHandler)
	}

	writeClusterHandler := http.HandlerFunc(r.handler.ProvisionCluster)
	if r.idempMiddle != nil {
		writeClusterHandler = r.idempMiddle.WrapRequired(constants.EndpointClusters, writeClusterHandler)
	}
	readClusterHandler := http.HandlerFunc(r.handler.GetCluster)

	if r.rbacMiddle != nil {
		readGuarded := r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, authz.ActionRead, readClusterHandler)
		writeGuarded := r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, authz.ActionWrite, writeClusterHandler)
		mux.HandleFunc(constants.EndpointClusters, func(w http.ResponseWriter, req *http.Request) {
			switch req.Method {
			case http.MethodGet:
				readGuarded(w, req)
			case http.MethodPost:
				writeGuarded(w, req)
			default:
				middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
			}
		})
		mux.HandleFunc(constants.EndpointClustersPosture, r.rbacMiddle.RequirePermission(
			authz.ResourceInfrastructure,
			authz.ActionRead,
			postureHandler,
		))
		mux.HandleFunc(constants.EndpointCloudResources, r.rbacMiddle.RequirePermission(
			authz.ResourceInfrastructure,
			authz.ActionWrite,
			crHandler,
		))
		mux.HandleFunc(constants.EndpointCloudResourcesReconcile, r.rbacMiddle.RequirePermission(
			authz.ResourceInfrastructure,
			authz.ActionWrite,
			reconcileHandler,
		))
		return
	}

	mux.HandleFunc(constants.EndpointClusters, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			readClusterHandler(w, req)
		case http.MethodPost:
			writeClusterHandler(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	mux.HandleFunc(constants.EndpointClustersPosture, postureHandler)
	mux.HandleFunc(constants.EndpointCloudResources, crHandler)
	mux.HandleFunc(constants.EndpointCloudResourcesReconcile, reconcileHandler)
}
