/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY REST HANDLER (V.3 role 02)

 1. Role:
    - Exposes HTTP endpoints for image admission assessment, security waiver creation,
      and runtime digest inventory tracking.
 2. Invariants:
    - Zero business logic in handlers; strict JSON decoding and typed error status mapping.
    - Zero inline comments below this header.
*/
package restv1

import (
	"encoding/json"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/service"
	"internal-developer-platform/src/shared/errors"
)

type ImageSecurityHandler struct {
	svc *service.ImageSecurityService
}

func NewImageSecurityHandler(svc *service.ImageSecurityService) *ImageSecurityHandler {
	return &ImageSecurityHandler{svc: svc}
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

func (h *ImageSecurityHandler) HandleAssessScan(w http.ResponseWriter, r *http.Request) {
	var cmd contracts.ImageScanCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeDomainError(w, errors.NewValidationError("invalid JSON payload"))
		return
	}
	verdict, err := h.svc.AssessImageAdmission(r.Context(), cmd)
	if err != nil {
		if verdict.ScanStatus == contracts.ScanStatusBlocked {
			writeJSON(w, http.StatusServiceUnavailable, verdict)
			return
		}
		writeDomainError(w, err)
		return
	}
	status := http.StatusOK
	if !verdict.Admitted {
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, verdict)
}

func (h *ImageSecurityHandler) HandleCreateWaiver(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TenantID    string                            `json:"tenantId"`
		ImageDigest string                            `json:"imageDigest"`
		Waiver      contracts.SecurityExceptionWaiver `json:"waiver"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeDomainError(w, errors.NewValidationError("invalid JSON payload"))
		return
	}
	if err := h.svc.CreateWaiver(r.Context(), req.TenantID, req.ImageDigest, req.Waiver); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "created"})
}

func (h *ImageSecurityHandler) HandleInventory(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
		items, err := h.svc.ListRuntimeInventory(r.Context(), tenantID)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return
	}
	var entry contracts.RuntimeDigestInventoryEntry
	if err := json.NewDecoder(r.Body).Decode(&entry); err != nil {
		writeDomainError(w, errors.NewValidationError("invalid JSON payload"))
		return
	}
	if err := h.svc.RecordRuntimeInventory(r.Context(), entry); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "recorded"})
}

func (h *ImageSecurityHandler) HandleInventoryByDigest(w http.ResponseWriter, r *http.Request) {
	tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
	digest := strings.TrimSpace(r.URL.Query().Get("digest"))
	items, err := h.svc.FindWorkloadsByDigest(r.Context(), tenantID, digest)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"digest": digest, "workloads": items})
}
