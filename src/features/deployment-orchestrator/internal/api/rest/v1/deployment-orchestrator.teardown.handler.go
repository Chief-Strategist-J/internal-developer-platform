package restv1

import (
	"net/http"
	"strings"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

func (h *DeploymentOrchestratorHandler) HandleTeardownWorkload(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if err := h.svc.TeardownWorkload(r.Context(), ownTenant(r, ""), query.Get("namespace"), query.Get("name"), principalSubjectID(r)); err != nil {
		writeDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *DeploymentOrchestratorHandler) HandleListImages(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.PresentImages(r.Context(), ownTenant(r, ""), constants.DeploymentImageScanRuns)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, list)
}

func (h *DeploymentOrchestratorHandler) HandleDeleteRunImage(w http.ResponseWriter, r *http.Request) {
	runID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, constants.EndpointDeploymentsPrefix), constants.EndpointDeploymentImageSuffix)
	if !contracts.ValidRunID(runID) {
		writeDomainError(w, r, errors.NewValidationError("invalid deployment run id"))
		return
	}
	if err := h.svc.DeleteRunImage(r.Context(), ownTenant(r, ""), runID, principalSubjectID(r)); err != nil {
		writeDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
