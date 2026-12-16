/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONFIGMAP & SECRET METADATA REST HANDLERS (V.3 role 02)

 1. Role:
    - HTTP REST handlers for Section 10 (ConfigMaps CRUD and Secrets metadata-only + controlled create/update).
 2. Invariants:
    - Secret values are never returned in any response.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
)

func (h *ClusterInfoHandler) ListClusterConfigMaps(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	ns := r.URL.Query().Get(contracts.QueryNamespace)
	page, err := h.svc.ListConfigMaps(r.Context(), tenant, r.PathValue("clusterId"), ns, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, nsID(func(c contracts.ConfigMapInfo) string { return c.Namespace }, func(c contracts.ConfigMapInfo) string { return c.Name }), middleware.BuildFilterHash("namespace="+ns))
}

func (h *ClusterInfoHandler) CreateClusterConfigMap(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.CreateConfigMapRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	out, err := h.svc.CreateConfigMap(r.Context(), actor, r.PathValue("clusterId"), req, isPlatformScope(r))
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

func (h *ClusterInfoHandler) GetClusterConfigMap(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	scope := service.ClusterScope{TenantID: tenant, ClusterID: r.PathValue("clusterId"), Platform: isPlatformScope(r)}
	ref := service.ResourceRef{ClusterID: scope.ClusterID, Namespace: r.PathValue("namespace"), Name: r.PathValue("name")}
	out, err := h.svc.GetConfigMap(r.Context(), scope, ref)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) PatchClusterConfigMap(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.UpdateConfigMapRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	target := service.WorkloadTarget{ClusterID: r.PathValue("clusterId"), Namespace: r.PathValue("namespace"), Name: r.PathValue("name")}
	out, err := h.svc.UpdateConfigMap(r.Context(), actor, target, req, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) DeleteClusterConfigMap(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	ref := service.ResourceRef{ClusterID: r.PathValue("clusterId"), Namespace: r.PathValue("namespace"), Name: r.PathValue("name")}
	out, err := h.svc.DeleteConfigMap(r.Context(), actor, ref, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) ListClusterSecrets(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	ns := r.URL.Query().Get(contracts.QueryNamespace)
	page, err := h.svc.ListSecrets(r.Context(), tenant, r.PathValue("clusterId"), ns, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, nsID(func(s contracts.SecretMetadataInfo) string { return s.Namespace }, func(s contracts.SecretMetadataInfo) string { return s.Name }), middleware.BuildFilterHash("namespace="+ns))
}

func (h *ClusterInfoHandler) GetClusterSecret(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	scope := service.ClusterScope{TenantID: tenant, ClusterID: r.PathValue("clusterId"), Platform: isPlatformScope(r)}
	ref := service.ResourceRef{ClusterID: scope.ClusterID, Namespace: r.PathValue("namespace"), Name: r.PathValue("name")}
	out, err := h.svc.GetSecret(r.Context(), scope, ref)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) CreateClusterSecret(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.CreateSecretRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	out, err := h.svc.CreateOrUpdateSecret(r.Context(), actor, r.PathValue("clusterId"), req, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	status := http.StatusCreated
	if actor.DryRun || req.Upsert {
		status = http.StatusOK
	}
	middleware.WriteSuccessEnvelope(w, r, status, out)
}
