/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER SETTINGS REST HANDLERS (V.3 role 15)

 1. Role:
    - HTTP handlers of GET, PUT and DELETE /api/v1/docker/settings (per-tenant Docker overrides over the server defaults).
 2. Invariants:
    - Closed-schema JSON decoding, tenant from the verified principal only, Problem Details on every failure.
    - Reads carry the version ETag (absent when the tenant has no row); PUT and DELETE honour If-Match; DELETE answers 204.
    - Zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
)

func (h *DockerHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetSettings(r.Context(), tenant)
	if err != nil {
		dockerFail(w, r, err)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, out, out.Version)
}

func (h *DockerHandler) PutSettings(w http.ResponseWriter, r *http.Request) {
	who, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.UpdateDockerSettingsRequest
	if st, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, st, code, err.Error())
		return
	}
	out, err := h.svc.PutSettings(r.Context(), who, r.Header.Get(constants.HeaderIfMatch), req)
	if err != nil {
		dockerFail(w, r, err)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, out, out.Version)
}

func (h *DockerHandler) ResetSettings(w http.ResponseWriter, r *http.Request) {
	who, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	if err := h.svc.ResetSettings(r.Context(), who, r.Header.Get(constants.HeaderIfMatch)); err != nil {
		dockerFail(w, r, err)
		return
	}
	dockerNoContent(w, r)
}
