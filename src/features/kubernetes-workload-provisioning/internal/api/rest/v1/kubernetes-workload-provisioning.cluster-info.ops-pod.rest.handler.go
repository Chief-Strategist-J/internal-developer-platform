/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POD OPS REST HANDLERS (V.3 role 02)

 1. Role:
    - HTTP REST handlers for Section 7 (pods list, detail, containers, logs, events, metrics, delete, exec).
 2. Invariants:
    - Pod exec fails closed with 403 FORBIDDEN by default; logs sanitize and bound output.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
)

func podTargetFromReq(r *http.Request) service.PodTarget {
	return service.PodTarget{
		ClusterID: r.PathValue("clusterId"),
		Namespace: r.PathValue("namespace"),
		PodName:   r.PathValue("podName"),
	}
}

func (h *ClusterInfoHandler) ListClusterPods(w http.ResponseWriter, r *http.Request) {
	if wantsWatch(r) {
		h.watch(w, r, contracts.WatchResourcePods)
		return
	}
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	filter := service.PodListFilter{
		ClusterID: r.PathValue("clusterId"), Namespace: q.Get(contracts.QueryNamespace),
		Node: q.Get(contracts.QueryNode), Phase: q.Get(contracts.QueryPhase),
	}
	if err := rules.ValidatePodPhase(filter.Phase); err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return
	}
	page, err := h.svc.ListClusterPods(r.Context(), tenant, filter, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, nsID(func(p contracts.PodInfo) string { return p.Namespace }, func(p contracts.PodInfo) string { return p.Name }), middleware.BuildFilterHash("ns="+filter.Namespace, "node="+filter.Node, "phase="+filter.Phase))
}

func (h *ClusterInfoHandler) GetClusterPod(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetClusterPod(r.Context(), tenant, podTargetFromReq(r), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) GetPodContainers(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	target := podTargetFromReq(r)
	page, err := h.svc.PodContainers(r.Context(), tenant, target, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(c contracts.ContainerInfo) string { return c.Name }, middleware.BuildFilterHash("containers="+target.Namespace+"/"+target.PodName))
}

func (h *ClusterInfoHandler) GetPodLogs(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	logsQuery, qErr := rules.ParsePodLogsQuery(r.URL.Query())
	if qErr != nil {
		middleware.WriteDomainError(w, r, qErr, http.StatusBadRequest)
		return
	}
	out, err := h.svc.PodLogs(r.Context(), tenant, podTargetFromReq(r), logsQuery, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) GetPodEvents(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	target := podTargetFromReq(r)
	page, err := h.svc.PodEvents(r.Context(), tenant, target, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(e contracts.EventInfo) string {
		return e.Namespace + "/" + e.ObjectKind + "/" + e.ObjectName + "/" + e.Reason
	}, middleware.BuildFilterHash("podEvents="+target.Namespace+"/"+target.PodName))
}

func (h *ClusterInfoHandler) GetPodMetrics(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.PodMetrics(r.Context(), tenant, podTargetFromReq(r), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) DeleteClusterPod(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	out, err := h.svc.DeleteClusterPod(r.Context(), actor, podTargetFromReq(r), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) ExecClusterPod(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.PodExecRequest
	if !decodeBodyOrEmpty(w, r, &req) {
		return
	}
	err := h.svc.ExecPod(r.Context(), actor, podTargetFromReq(r), req, isPlatformScope(r))
	middleware.WriteDomainError(w, r, err, http.StatusForbidden)
}
