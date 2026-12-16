/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION ROUTER (V.3 role 15)

 1. Role:
    - Registers the cluster information endpoints; reads need infrastructure:read, creates need infrastructure:write and an Idempotency-Key.
 2. Invariants:
    - Paths come from system constants. Zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type ClusterInfoRouter struct {
	handler     *ClusterInfoHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewClusterInfoRouter(h *ClusterInfoHandler, rbac *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *ClusterInfoRouter {
	return &ClusterInfoRouter{handler: h, rbacMiddle: rbac, idempMiddle: idemp}
}

func (r *ClusterInfoRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, next)
}

func (r *ClusterInfoRouter) idem(path string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(path, next)
}

func (r *ClusterInfoRouter) readOnly(mux *http.ServeMux, path string, get http.HandlerFunc) {
	read := r.guard(authz.ActionRead, get)
	mux.HandleFunc(path, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
			return
		}
		read(w, req)
	})
}

func (r *ClusterInfoRouter) readWrite(mux *http.ServeMux, path string, get, post http.HandlerFunc) {
	read, write := r.guard(authz.ActionRead, get), r.guard(authz.ActionWrite, r.idem(path, post))
	mux.HandleFunc(path, func(w http.ResponseWriter, req *http.Request) {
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

func (r *ClusterInfoRouter) RegisterRoutes(mux *http.ServeMux) {
	h := r.handler
	r.readOnly(mux, constants.EndpointClusterOverview, h.Overview)
	r.readOnly(mux, constants.EndpointClusterNodes, h.Nodes)
	r.readOnly(mux, constants.EndpointClusterServices, h.Services)
	r.readOnly(mux, constants.EndpointClusterIngresses, h.Ingresses)
	r.readOnly(mux, constants.EndpointClusterNetworkPolicies, h.NetworkPolicies)
	r.readOnly(mux, constants.EndpointClusterVolumes, h.PersistentVolumes)
	r.readOnly(mux, constants.EndpointClusterStorageClasses, h.StorageClasses)
	r.readOnly(mux, constants.EndpointClusterWorkloads, h.Workloads)
	r.readOnly(mux, constants.EndpointClusterPods, h.Pods)
	r.readOnly(mux, constants.EndpointClusterAutoscalers, h.Autoscalers)
	r.readOnly(mux, constants.EndpointClusterEvents, h.Events)
	r.readOnly(mux, constants.EndpointClusterFootprint, h.Footprint)
	r.readWrite(mux, constants.EndpointClusterNamespaces, h.ListNamespaces, h.CreateNamespace)
	r.readWrite(mux, constants.EndpointClusterClaims, h.Claims, h.CreateClaim)
}
