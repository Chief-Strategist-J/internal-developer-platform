/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER & NODE OPS REST HANDLERS (V.3 role 02)

 1. Role:
    - HTTP REST handlers for Section 3 (Cluster detail, patch, delete, connect, health, version,
    capabilities, events, nodes, namespaces, refresh) and Section 4 (Node detail, pods, metrics,
    events, cordon, uncordon, drain).
 2. Invariants:
    - Strict JSON decoding, verified principal tenant, ETag/If-Match on cluster metadata, cursor pagination.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func decodeOptionalStrictJSON(r *http.Request, dst any) bool {
	if r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0 {
		return true
	}
	return false
}

func decodeBodyOrEmpty(w http.ResponseWriter, r *http.Request, dst any) bool {
	if decodeOptionalStrictJSON(r, dst) {
		return true
	}
	if status, code, err := middleware.DecodeStrictJSON(r, dst); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return false
	}
	return true
}

func (h *ClusterInfoHandler) GetClusterDetail(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetClusterDetail(r.Context(), tenant, r.PathValue("clusterId"), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, out, out.Version)
}

func (h *ClusterInfoHandler) PatchClusterMetadata(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.UpdateClusterMetadataRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	ifMatch := r.Header.Get(constants.HeaderIfMatch)
	out, err := h.svc.UpdateClusterMetadata(r.Context(), actor, r.PathValue("clusterId"), ifMatch, req)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, out, out.Version)
}

func (h *ClusterInfoHandler) DeleteCluster(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	out, err := h.svc.DeleteCluster(r.Context(), actor, r.PathValue("clusterId"), r.Header.Get(constants.HeaderIfMatch))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) ConnectCluster(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	out, err := h.svc.ConnectCluster(r.Context(), actor, r.PathValue("clusterId"))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) ClusterHealth(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.ClusterHealth(r.Context(), tenant, r.PathValue("clusterId"), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) ClusterVersion(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.ClusterVersion(r.Context(), tenant, r.PathValue("clusterId"), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) ClusterCapabilities(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.ClusterCapabilities(r.Context(), tenant, r.PathValue("clusterId"), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) ClusterEvents(w http.ResponseWriter, r *http.Request) {
	if wantsWatch(r) {
		h.watch(w, r, contracts.WatchResourceEvents)
		return
	}
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	ns, evType := q.Get(contracts.QueryNamespace), q.Get(contracts.QueryType)
	scope := service.ClusterScope{TenantID: tenant, ClusterID: r.PathValue("clusterId"), Platform: isPlatformScope(r)}
	page, err := h.svc.ClusterEvents(r.Context(), scope, ns, evType)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(e contracts.EventInfo) string {
		return e.Namespace + "/" + e.ObjectKind + "/" + e.ObjectName + "/" + e.Reason
	}, middleware.BuildFilterHash("namespace="+ns, "type="+evType))
}

func (h *ClusterInfoHandler) ClusterNodes(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	clusterID := r.PathValue("clusterId")
	if !isPlatformScope(r) {
		agg, err := h.svc.ClusterNodeAggregate(r.Context(), tenant, clusterID)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return
		}
		writeRead(w, r, agg)
		return
	}
	page, err := h.svc.ClusterNodes(r.Context(), tenant, clusterID, true)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(n contracts.NodeInfo) string { return n.Name }, middleware.BuildFilterHash("nodes", clusterID))
}

func (h *ClusterInfoHandler) ClusterNamespaces(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	clusterID := r.PathValue("clusterId")
	page, err := h.svc.ClusterNamespaces(r.Context(), tenant, clusterID, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(n contracts.NamespaceInfo) string { return n.Name }, middleware.BuildFilterHash("namespaces", clusterID))
}

func (h *ClusterInfoHandler) RefreshCluster(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	out, err := h.svc.RefreshCluster(r.Context(), actor, r.PathValue("clusterId"), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) GetNodeDetail(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.NodeDetail(r.Context(), tenant, r.PathValue("clusterId"), r.PathValue("nodeName"), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) GetNodePods(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	nodeName := r.PathValue("nodeName")
	page, err := h.svc.NodePods(r.Context(), tenant, r.PathValue("clusterId"), nodeName, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, nsID(func(p contracts.PodInfo) string { return p.Namespace }, func(p contracts.PodInfo) string { return p.Name }), middleware.BuildFilterHash("node="+nodeName))
}

func (h *ClusterInfoHandler) GetNodeMetrics(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.NodeMetrics(r.Context(), tenant, r.PathValue("clusterId"), r.PathValue("nodeName"), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) GetNodeEvents(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	nodeName := r.PathValue("nodeName")
	page, err := h.svc.NodeEvents(r.Context(), tenant, r.PathValue("clusterId"), nodeName, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(e contracts.EventInfo) string {
		return e.Namespace + "/" + e.ObjectKind + "/" + e.ObjectName + "/" + e.Reason
	}, middleware.BuildFilterHash("nodeEvents="+nodeName))
}

func (h *ClusterInfoHandler) CordonNode(w http.ResponseWriter, r *http.Request) {
	h.setNodeSchedulable(w, r, true)
}

func (h *ClusterInfoHandler) UncordonNode(w http.ResponseWriter, r *http.Request) {
	h.setNodeSchedulable(w, r, false)
}

func (h *ClusterInfoHandler) setNodeSchedulable(w http.ResponseWriter, r *http.Request, unschedulable bool) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	if !isPlatformScope(r) {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewForbiddenError("node cordon requires platform operator permissions"))
		return
	}
	out, err := h.svc.SetNodeSchedulable(r.Context(), actor, r.PathValue("clusterId"), r.PathValue("nodeName"), unschedulable)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) DrainNode(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	if !isPlatformScope(r) {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewForbiddenError("node drain requires platform operator permissions"))
		return
	}
	var req contracts.DrainNodeRequest
	if !decodeBodyOrEmpty(w, r, &req) {
		return
	}
	out, err := h.svc.DrainNode(r.Context(), actor, r.PathValue("clusterId"), r.PathValue("nodeName"), req)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}
