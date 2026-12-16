/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NETWORK & STORAGE OPS REST HANDLERS (V.3 role 02)

 1. Role:
    - HTTP REST handlers for Section 8 (services CRUD, ingresses, network-policies, endpoints) and
    Section 9 (storage classes, persistent volumes, persistent volume claims CRUD).
 2. Invariants:
    - Strict JSON decoding, verified principal tenant, cursor pagination.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
)

func (h *ClusterInfoHandler) ListClusterServices(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	ns := r.URL.Query().Get(contracts.QueryNamespace)
	page, err := h.svc.ListClusterServices(r.Context(), tenant, r.PathValue("clusterId"), ns, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, nsID(func(s contracts.ServiceInfo) string { return s.Namespace }, func(s contracts.ServiceInfo) string { return s.Name }), middleware.BuildFilterHash("namespace="+ns))
}

func (h *ClusterInfoHandler) CreateClusterService(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.CreateServiceRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	out, err := h.svc.CreateClusterService(r.Context(), actor, r.PathValue("clusterId"), req, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	status := http.StatusCreated
	if actor.DryRun {
		status = http.StatusOK
	}
	middleware.WriteSuccessEnvelope(w, r, status, out)
}

func (h *ClusterInfoHandler) GetClusterService(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	scope := service.ClusterScope{TenantID: tenant, ClusterID: r.PathValue("clusterId"), Platform: isPlatformScope(r)}
	ref := service.ResourceRef{ClusterID: scope.ClusterID, Namespace: r.PathValue("namespace"), Name: r.PathValue("name")}
	out, err := h.svc.GetClusterService(r.Context(), scope, ref)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) PatchClusterService(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.UpdateServiceRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	target := service.WorkloadTarget{ClusterID: r.PathValue("clusterId"), Namespace: r.PathValue("namespace"), Name: r.PathValue("name")}
	out, err := h.svc.UpdateClusterService(r.Context(), actor, target, req, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) DeleteClusterService(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	ref := service.ResourceRef{ClusterID: r.PathValue("clusterId"), Namespace: r.PathValue("namespace"), Name: r.PathValue("name")}
	out, err := h.svc.DeleteClusterService(r.Context(), actor, ref, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) ListClusterIngresses(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	ns := r.URL.Query().Get(contracts.QueryNamespace)
	page, err := h.svc.ListClusterIngresses(r.Context(), tenant, r.PathValue("clusterId"), ns, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, nsID(func(i contracts.IngressInfo) string { return i.Namespace }, func(i contracts.IngressInfo) string { return i.Name }), middleware.BuildFilterHash("namespace="+ns))
}

func (h *ClusterInfoHandler) GetClusterIngress(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	scope := service.ClusterScope{TenantID: tenant, ClusterID: r.PathValue("clusterId"), Platform: isPlatformScope(r)}
	ref := service.ResourceRef{ClusterID: scope.ClusterID, Namespace: r.PathValue("namespace"), Name: r.PathValue("name")}
	out, err := h.svc.GetClusterIngress(r.Context(), scope, ref)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) ListClusterNetworkPolicies(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.ClusterNetworkPolicies(r.Context(), tenant, r.PathValue("clusterId"), r.URL.Query().Get(contracts.QueryNamespace), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) ListClusterEndpoints(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	ns, svcName := q.Get(contracts.QueryNamespace), q.Get(contracts.QueryService)
	scope := service.ClusterScope{TenantID: tenant, ClusterID: r.PathValue("clusterId"), Platform: isPlatformScope(r)}
	page, err := h.svc.ClusterEndpoints(r.Context(), scope, ns, svcName)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, nsID(func(e contracts.EndpointInfo) string { return e.Namespace }, func(e contracts.EndpointInfo) string { return e.Name }), middleware.BuildFilterHash("ns="+ns, "svc="+svcName))
}

func (h *ClusterInfoHandler) ListClusterStorageClasses(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	page, err := h.svc.ClusterStorageClasses(r.Context(), tenant, r.PathValue("clusterId"), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(s contracts.StorageClassInfo) string { return s.Name }, middleware.BuildFilterHash("storage-classes"))
}

func (h *ClusterInfoHandler) ListClusterPersistentVolumes(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	ns := r.URL.Query().Get(contracts.QueryNamespace)
	page, err := h.svc.ClusterPersistentVolumes(r.Context(), tenant, r.PathValue("clusterId"), ns, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(v contracts.PersistentVolumeInfo) string { return v.Name }, middleware.BuildFilterHash("namespace="+ns))
}

func (h *ClusterInfoHandler) ListClusterClaims(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	ns := r.URL.Query().Get(contracts.QueryNamespace)
	page, err := h.svc.ClusterClaims(r.Context(), tenant, r.PathValue("clusterId"), ns, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, nsID(func(c contracts.ClaimInfo) string { return c.Namespace }, func(c contracts.ClaimInfo) string { return c.Name }), middleware.BuildFilterHash("namespace="+ns))
}

func (h *ClusterInfoHandler) CreateClusterClaim(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.CreateClaimRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	res, err := h.svc.CreateClusterClaim(r.Context(), actor, r.PathValue("clusterId"), req)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, createStatus(res), res)
}

func (h *ClusterInfoHandler) GetClusterClaim(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	scope := service.ClusterScope{TenantID: tenant, ClusterID: r.PathValue("clusterId"), Platform: isPlatformScope(r)}
	ref := service.ResourceRef{ClusterID: scope.ClusterID, Namespace: r.PathValue("namespace"), Name: r.PathValue("name")}
	out, err := h.svc.GetClusterClaim(r.Context(), scope, ref)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) DeleteClusterClaim(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	ref := service.ResourceRef{ClusterID: r.PathValue("clusterId"), Namespace: r.PathValue("namespace"), Name: r.PathValue("name")}
	out, err := h.svc.DeleteClusterClaim(r.Context(), actor, ref, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}
