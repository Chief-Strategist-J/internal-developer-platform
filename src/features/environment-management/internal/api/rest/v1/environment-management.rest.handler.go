/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT REST HANDLER (V.3 role 02)

 1. Role:
    - Exposes HTTP endpoints for API-driven GCP project onboarding (CREATE_NEW / ATTACH_EXISTING)
      and tenant project listing.
 2. Invariants:
    - Zero business logic; zero inline comments below this header.
*/
package restv1

import (
	"encoding/json"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/shared/errors"
)

type EnvironmentManagementHandler struct {
	svc *service.EnvironmentManagementService
}

func NewEnvironmentManagementHandler(svc *service.EnvironmentManagementService) *EnvironmentManagementHandler {
	return &EnvironmentManagementHandler{svc: svc}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeDomainError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.IsNotFoundError(err):
		status = http.StatusNotFound
	case errors.IsConflictError(err):
		status = http.StatusConflict
	case errors.IsUnauthorizedError(err):
		status = http.StatusUnauthorized
	case errors.IsForbiddenError(err):
		status = http.StatusForbidden
	case strings.Contains(err.Error(), "unavailable") || strings.Contains(err.Error(), "rate limited"):
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func (h *EnvironmentManagementHandler) HandleInitializeProject(w http.ResponseWriter, r *http.Request) {
	var cmd contracts.InitializeProjectCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeDomainError(w, errors.NewValidationError("invalid JSON payload"))
		return
	}
	rec, err := h.svc.InitializeProject(r.Context(), cmd)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (h *EnvironmentManagementHandler) HandleListProjects(w http.ResponseWriter, r *http.Request) {
	tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
	items, err := h.svc.ListProjects(r.Context(), tenantID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
