/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NODE CAPACITY LIMIT REST HANDLERS (V.3 role 02)

 1. Role:
    - GET lists the limits; PUT sets or clears one node limit with If-Match, "0" when none exists yet.
 2. Invariants:
    - Zero inline comments below this header.
*/
package restv1

import (
	"net/http"
	"strconv"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (h *ClusterInfoHandler) ListCapacityLimits(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.ListCapacityLimits(r.Context(), tenant, r.PathValue("clusterId"), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) SetCapacityLimit(w http.ResponseWriter, r *http.Request) {
	actor, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	if !isPlatformScope(r) {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewForbiddenError("capacity limits are set by platform operators"))
		return
	}
	var req contracts.SetCapacityLimitRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	limit, err := capacityLimitFrom(r, req)
	if err == nil {
		limit, err = h.svc.SetCapacityLimit(r.Context(), actor, r.PathValue("clusterId"), limit)
	}
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	w.Header().Set(constants.HeaderETag, `"`+strconv.FormatInt(limit.Version, 10)+`"`)
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, limit)
}

func capacityLimitFrom(r *http.Request, req contracts.SetCapacityLimitRequest) (contracts.CapacityLimit, error) {
	limit := contracts.CapacityLimit{NodeName: r.PathValue(contracts.PathNodeName)}
	if req.CPUMillis != nil {
		if *req.CPUMillis < 1 {
			return limit, sharedErrors.NewValidationError("cpuMillis must be 1 or greater, or null to clear the limit").At("cpuMillis")
		}
		limit.CPUMillis = *req.CPUMillis
	}
	match := r.Header.Get(constants.HeaderIfMatch)
	if match == contracts.ETagNoLimit {
		return limit, nil
	}
	version, err := rules.ParseIfMatchVersion(match)
	limit.Version = version
	return limit, err
}
