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

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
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

func (r *ClusterInfoRouter) traced(path string, next http.HandlerFunc) http.HandlerFunc {
	if next == nil {
		return nil
	}
	return instrument.TracedHandler(contracts.SpanClusterAPIPrefix+path, func(w http.ResponseWriter, req *http.Request) {
		instrument.SetAttrs(req.Context(), requestAttrs(req)...)
		middleware.BindPrincipalDBScope(isPlatformScope, next)(w, req)
	})
}

func requestAttrs(req *http.Request) []attribute.KeyValue {
	pairs := [][2]string{
		{contracts.AttrClusterID, req.PathValue(contracts.PathClusterID)},
		{contracts.AttrNamespace, req.PathValue(contracts.PathNamespace)},
		{contracts.AttrResourceKind, req.PathValue(contracts.PathKind)},
		{contracts.AttrResourceName, firstNonEmpty(req.PathValue(contracts.PathName), req.PathValue(contracts.PathPodName), req.PathValue(contracts.PathNodeName))},
		{contracts.AttrOperation, req.Method + " " + req.Pattern},
	}
	out := make([]attribute.KeyValue, 0, len(pairs))
	for _, p := range pairs {
		if p[1] != "" {
			out = append(out, attribute.String(p[0], p[1]))
		}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func (r *ClusterInfoRouter) idem(path string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(path, next)
}

func (r *ClusterInfoRouter) readOnly(mux *http.ServeMux, path string, get http.HandlerFunc) {
	read := r.guard(authz.ActionRead, r.traced(path, get))
	mux.HandleFunc(path, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
			return
		}
		read(w, req)
	})
}

func (r *ClusterInfoRouter) readWrite(mux *http.ServeMux, path string, get, post http.HandlerFunc) {
	read, write := r.guard(authz.ActionRead, r.traced(path, get)), r.guard(authz.ActionWrite, r.idem(path, r.traced(path, post)))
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

type methodHandlers struct {
	get   http.HandlerFunc
	patch http.HandlerFunc
	del   http.HandlerFunc
}

func (r *ClusterInfoRouter) postOnly(mux *http.ServeMux, path string, post http.HandlerFunc) {
	write := r.guard(authz.ActionWrite, r.idem(path, r.traced(path, post)))
	mux.HandleFunc(path, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
			return
		}
		write(w, req)
	})
}

func (r *ClusterInfoRouter) putOnly(mux *http.ServeMux, path string, put http.HandlerFunc) {
	write := r.guard(authz.ActionWrite, r.idem(path, r.traced(path, put)))
	mux.HandleFunc(path, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPut {
			middleware.WriteMethodNotAllowed(w, req, http.MethodPut)
			return
		}
		write(w, req)
	})
}

func (r *ClusterInfoRouter) readDelete(mux *http.ServeMux, path string, get, del http.HandlerFunc) {
	read, remove := r.guard(authz.ActionRead, r.traced(path, get)), r.guard(authz.ActionWrite, r.traced(path, del))
	mux.HandleFunc(path, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			read(w, req)
		case http.MethodDelete:
			remove(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodDelete)
		}
	})
}

func (r *ClusterInfoRouter) readPatchDelete(mux *http.ServeMux, path string, h methodHandlers) {
	read := r.guard(authz.ActionRead, r.traced(path, h.get))
	patch := r.guard(authz.ActionWrite, r.idem(path, r.traced(path, h.patch)))
	remove := r.guard(authz.ActionWrite, r.traced(path, h.del))
	mux.HandleFunc(path, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			read(w, req)
		case http.MethodPatch:
			patch(w, req)
		case http.MethodDelete:
			remove(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPatch, http.MethodDelete)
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
	r.registerClusterAndNodeRoutes(mux)
	r.registerNamespaceAndWorkloadRoutes(mux)
	r.registerPodAndNetworkRoutes(mux)
	r.registerStorageAndConfigRoutes(mux)
}

func (r *ClusterInfoRouter) registerClusterAndNodeRoutes(mux *http.ServeMux) {
	h := r.handler
	r.readPatchDelete(mux, constants.EndpointClusterByID, methodHandlers{get: h.GetClusterDetail, patch: h.PatchClusterMetadata, del: h.DeleteCluster})
	r.postOnly(mux, constants.EndpointClusterByIDConnect, h.ConnectCluster)
	r.readOnly(mux, constants.EndpointClusterByIDHealth, h.ClusterHealth)
	r.readOnly(mux, constants.EndpointClusterByIDVersion, h.ClusterVersion)
	r.readOnly(mux, constants.EndpointClusterByIDCapabilities, h.ClusterCapabilities)
	r.readOnly(mux, constants.EndpointClusterByIDEvents, h.ClusterEvents)
	r.readOnly(mux, constants.EndpointClusterByIDNetwork, h.ClusterNetwork)
	r.readOnly(mux, constants.EndpointClusterByIDNodes, h.ClusterNodes)
	r.readWrite(mux, constants.EndpointClusterByIDNamespaces, h.ClusterNamespaces, h.CreateClusterNamespace)
	r.postOnly(mux, constants.EndpointClusterByIDRefresh, h.RefreshCluster)
	r.readOnly(mux, constants.EndpointClusterByIDCapacityLimits, h.ListCapacityLimits)
	r.putOnly(mux, constants.EndpointClusterNodeCapacityLimit, h.SetCapacityLimit)
	r.readOnly(mux, constants.EndpointClusterNodeByName, h.GetNodeDetail)
	r.readOnly(mux, constants.EndpointClusterNodePods, h.GetNodePods)
	r.readOnly(mux, constants.EndpointClusterNodeMetrics, h.GetNodeMetrics)
	r.readOnly(mux, constants.EndpointClusterNodeEvents, h.GetNodeEvents)
	r.postOnly(mux, constants.EndpointClusterNodeCordon, h.CordonNode)
	r.postOnly(mux, constants.EndpointClusterNodeUncordon, h.UncordonNode)
	r.postOnly(mux, constants.EndpointClusterNodeDrain, h.DrainNode)
}

func (r *ClusterInfoRouter) registerNamespaceAndWorkloadRoutes(mux *http.ServeMux) {
	h := r.handler
	r.readPatchDelete(mux, constants.EndpointClusterNamespaceByName, methodHandlers{get: h.GetClusterNamespace, patch: h.PatchClusterNamespace, del: h.DeleteClusterNamespace})
	r.readOnly(mux, constants.EndpointClusterNamespaceQuotas, h.GetNamespaceQuotas)
	r.readOnly(mux, constants.EndpointClusterNamespaceLimits, h.GetNamespaceLimits)
	r.readOnly(mux, constants.EndpointClusterNamespaceEvents, h.GetNamespaceEvents)
	r.readWrite(mux, constants.EndpointClusterWorkloadsList, h.ListClusterWorkloads, h.CreateClusterWorkload)
	r.readPatchDelete(mux, constants.EndpointClusterWorkloadByKey, methodHandlers{get: h.GetClusterWorkload, patch: h.PatchClusterWorkload, del: h.DeleteClusterWorkload})
	r.postOnly(mux, constants.EndpointClusterWorkloadScale, h.ScaleClusterWorkload)
	r.postOnly(mux, constants.EndpointClusterWorkloadRestart, h.RestartClusterWorkload)
	r.readOnly(mux, constants.EndpointClusterWorkloadHistory, h.GetClusterWorkloadHistory)
	r.readOnly(mux, constants.EndpointClusterWorkloadStatus, h.GetClusterWorkloadStatus)
	r.postOnly(mux, constants.EndpointClusterWorkloadRollback, h.RollbackClusterWorkload)
}

func (r *ClusterInfoRouter) registerPodAndNetworkRoutes(mux *http.ServeMux) {
	h := r.handler
	r.readOnly(mux, constants.EndpointClusterPodsList, h.ListClusterPods)
	r.readOnly(mux, constants.EndpointClusterPodByName, h.GetClusterPod)
	r.readOnly(mux, constants.EndpointClusterPodContainers, h.GetPodContainers)
	r.readOnly(mux, constants.EndpointClusterPodLogs, h.GetPodLogs)
	r.readOnly(mux, constants.EndpointClusterPodEvents, h.GetPodEvents)
	r.readOnly(mux, constants.EndpointClusterPodMetrics, h.GetPodMetrics)
	r.postOnly(mux, constants.EndpointClusterPodDelete, h.DeleteClusterPod)
	r.postOnly(mux, constants.EndpointClusterPodExec, h.ExecClusterPod)
	r.readWrite(mux, constants.EndpointClusterServicesList, h.ListClusterServices, h.CreateClusterService)
	r.readPatchDelete(mux, constants.EndpointClusterServiceByName, methodHandlers{get: h.GetClusterService, patch: h.PatchClusterService, del: h.DeleteClusterService})
	r.readOnly(mux, constants.EndpointClusterIngressesList, h.ListClusterIngresses)
	r.readOnly(mux, constants.EndpointClusterIngressByName, h.GetClusterIngress)
	r.readOnly(mux, constants.EndpointClusterNetworkPoliciesList, h.ListClusterNetworkPolicies)
	r.readOnly(mux, constants.EndpointClusterEndpointsList, h.ListClusterEndpoints)
}

func (r *ClusterInfoRouter) registerStorageAndConfigRoutes(mux *http.ServeMux) {
	h := r.handler
	r.readOnly(mux, constants.EndpointClusterStorageClassesList, h.ListClusterStorageClasses)
	r.readOnly(mux, constants.EndpointClusterPVsList, h.ListClusterPersistentVolumes)
	r.readWrite(mux, constants.EndpointClusterPVCsList, h.ListClusterClaims, h.CreateClusterClaim)
	r.readDelete(mux, constants.EndpointClusterPVCByName, h.GetClusterClaim, h.DeleteClusterClaim)
	r.readWrite(mux, constants.EndpointClusterConfigMapsList, h.ListClusterConfigMaps, h.CreateClusterConfigMap)
	r.readPatchDelete(mux, constants.EndpointClusterConfigMapByName, methodHandlers{get: h.GetClusterConfigMap, patch: h.PatchClusterConfigMap, del: h.DeleteClusterConfigMap})
	r.readWrite(mux, constants.EndpointClusterSecretsList, h.ListClusterSecrets, h.CreateClusterSecret)
	r.readOnly(mux, constants.EndpointClusterSecretByName, h.GetClusterSecret)
}
