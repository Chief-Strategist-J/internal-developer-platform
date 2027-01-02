/*
ALGORITHM & ARCHITECTURE BLUEPRINT: WORKLOAD OPS REST HANDLERS (V.3 role 02)

 1. Role:
    - HTTP REST handlers for Section 6 (list, get, create, patch, delete, scale, restart, history, status, rollback).
 2. Invariants:
    - Strict JSON decoding, verified principal tenant, cursor pagination, Problem Details on errors.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func workloadTargetFromReq(r *http.Request) service.WorkloadTarget {
	return service.WorkloadTarget{
		ClusterID: r.PathValue("clusterId"),
		Kind:      r.PathValue("kind"),
		Namespace: r.PathValue("namespace"),
		Name:      r.PathValue("name"),
	}
}

func (h *ClusterInfoHandler) ListClusterWorkloads(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	query := contracts.ListQuery{Namespace: q.Get(contracts.QueryNamespace), Kind: q.Get(contracts.QueryKind)}
	page, err := h.svc.ListClusterWorkloads(r.Context(), tenant, r.PathValue("clusterId"), query, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(v contracts.WorkloadInfo) string { return v.Namespace + "/" + v.Kind + "/" + v.Name }, middleware.BuildFilterHash("ns="+query.Namespace, "kind="+query.Kind))
}

func (h *ClusterInfoHandler) GetClusterWorkload(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetClusterWorkload(r.Context(), tenant, workloadTargetFromReq(r), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) CreateClusterWorkload(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.CreateClusterWorkloadRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	out, err := h.svc.CreateClusterWorkload(r.Context(), actor, r.PathValue("clusterId"), req, isPlatformScope(r))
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

func (h *ClusterInfoHandler) PatchClusterWorkload(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.UpdateClusterWorkloadRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	out, err := h.svc.UpdateClusterWorkload(r.Context(), actor, workloadTargetFromReq(r), req, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) DeleteClusterWorkload(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	out, err := h.svc.DeleteClusterWorkload(r.Context(), actor, workloadTargetFromReq(r), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) ScaleClusterWorkload(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.ScaleWorkloadRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	if req.Replicas == nil {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewValidationError("replicas is required").At("replicas"))
		return
	}
	out, err := h.svc.ScaleClusterWorkload(r.Context(), actor, workloadTargetFromReq(r), *req.Replicas, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) RestartClusterWorkload(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	out, err := h.svc.RestartClusterWorkload(r.Context(), actor, workloadTargetFromReq(r), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ClusterInfoHandler) GetClusterWorkloadHistory(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	target := workloadTargetFromReq(r)
	page, err := h.svc.ClusterWorkloadHistory(r.Context(), tenant, target, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(rev contracts.WorkloadRevision) string { return rev.Name }, middleware.BuildFilterHash("history="+target.Namespace+"/"+target.Name))
}

func (h *ClusterInfoHandler) GetClusterWorkloadStatus(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.ClusterWorkloadStatus(r.Context(), tenant, workloadTargetFromReq(r), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) RollbackClusterWorkload(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.RollbackWorkloadRequest
	if !decodeBodyOrEmpty(w, r, &req) {
		return
	}
	out, err := h.svc.RollbackClusterWorkload(r.Context(), actor, workloadTargetFromReq(r), req, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}
