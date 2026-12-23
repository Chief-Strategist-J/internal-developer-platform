/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NAMESPACE OPS REST HANDLERS (V.3 role 02)

 1. Role:
    - HTTP REST handlers for Section 5 (create, get, patch, delete, quotas, limits, events).
 2. Invariants:
    - Strict JSON decoding, tenant principal enforcement, cursor pagination.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
)

func (h *ClusterInfoHandler) CreateClusterNamespace(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.CreateNamespaceRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	res, err := h.svc.CreateClusterNamespace(r.Context(), actor, r.PathValue("clusterId"), req)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, createStatus(res), res)
}

func (h *ClusterInfoHandler) GetClusterNamespace(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetClusterNamespace(r.Context(), tenant, r.PathValue("clusterId"), r.PathValue("namespace"), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeTagged(w, r, out, `"`+out.ResourceVersion+`"`)
}

func (h *ClusterInfoHandler) PatchClusterNamespace(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.UpdateNamespaceRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	ref := service.ResourceRef{ClusterID: r.PathValue("clusterId"), Namespace: r.PathValue("namespace")}
	out, err := h.svc.UpdateClusterNamespace(r.Context(), actor, ref, r.Header.Get(constants.HeaderIfMatch), req)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	w.Header().Set(constants.HeaderETag, `"`+out.ResourceVersion+`"`)
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) DeleteClusterNamespace(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	out, err := h.svc.DeleteClusterNamespace(r.Context(), actor, r.PathValue("clusterId"), r.PathValue("namespace"), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) GetNamespaceQuotas(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	ns := r.PathValue("namespace")
	page, err := h.svc.NamespaceQuotas(r.Context(), tenant, r.PathValue("clusterId"), ns, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(q contracts.QuotaUsage) string { return q.Name + "/" + q.Resource }, middleware.BuildFilterHash("quotas="+ns))
}

func (h *ClusterInfoHandler) GetNamespaceLimits(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	ns := r.PathValue("namespace")
	page, err := h.svc.NamespaceLimits(r.Context(), tenant, r.PathValue("clusterId"), ns, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(l contracts.LimitRangeInfo) string { return l.Name }, middleware.BuildFilterHash("limits="+ns))
}

func (h *ClusterInfoHandler) GetNamespaceEvents(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	ns := r.PathValue("namespace")
	page, err := h.svc.NamespaceEvents(r.Context(), tenant, r.PathValue("clusterId"), ns, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(e contracts.EventInfo) string {
		return e.Namespace + "/" + e.ObjectKind + "/" + e.ObjectName + "/" + e.Reason
	}, middleware.BuildFilterHash("nsEvents="+ns))
}
