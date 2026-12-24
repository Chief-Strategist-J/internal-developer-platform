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
	"net/http"
	"strings"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

type EnvironmentManagementHandler struct {
	svc *service.EnvironmentManagementService
}

func NewEnvironmentManagementHandler(svc *service.EnvironmentManagementService) *EnvironmentManagementHandler {
	return &EnvironmentManagementHandler{svc: svc}
}

func writeEnvelope[T any](w http.ResponseWriter, r *http.Request, status int, data T) {
	middleware.WriteSuccessEnvelope(w, r, status, data)
}

func writeVersionedEnvelope[T any](w http.ResponseWriter, r *http.Request, status int, data T, version int) {
	middleware.WriteVersionedSuccessEnvelope(w, r, status, data, int64(version))
}

func writeProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	middleware.WriteProblem(w, r, status, code, detail)
}

func mapStatusAndCode(err error, fallback int) (int, string) {
	switch {
	case errors.IsNotFoundError(err):
		return http.StatusNotFound, "NOT_FOUND"
	case errors.IsConflictError(err):
		return http.StatusConflict, "STATE_CONFLICT"
	case errors.IsUnauthorizedError(err):
		return http.StatusUnauthorized, "UNAUTHENTICATED"
	case errors.IsForbiddenError(err):
		return http.StatusForbidden, "FORBIDDEN"
	case errors.IsDownstreamUnavailableError(err), strings.Contains(err.Error(), "unavailable"), strings.Contains(err.Error(), "rate limited"):
		return http.StatusServiceUnavailable, constants.ErrCodeDependencyUnavailable
	case fallback == http.StatusInternalServerError && errors.IsValidationError(err):
		return http.StatusUnprocessableEntity, "VALIDATION_FAILED"
	case fallback == http.StatusUnprocessableEntity:
		return http.StatusUnprocessableEntity, "RULE_VIOLATED"
	default:
		return fallback, "VALIDATION_FAILED"
	}
}

const dependencyUnavailableDetail = "a required dependency is unavailable; retry the same request later"

func problemDetail(code string, err error) string {
	if code == constants.ErrCodeDependencyUnavailable {
		return dependencyUnavailableDetail
	}
	return err.Error()
}

func safeDetail(status int, code string, err error) string {
	if status >= http.StatusInternalServerError && code != constants.ErrCodeDependencyUnavailable {
		return "internal server error"
	}
	return problemDetail(code, err)
}

func bindPrincipalActor(w http.ResponseWriter, r *http.Request, field *string) bool {
	return middleware.BindPrincipalActor(w, r, field)
}

func writeDomainError(w http.ResponseWriter, r *http.Request, err error) {
	status, code := mapStatusAndCode(err, http.StatusBadRequest)
	middleware.WriteProblem(w, r, status, code, problemDetail(code, err))
}

func decodeStrictJSON[T any](r *http.Request, dst *T) (int, string, error) {
	return middleware.DecodeStrictJSON(r, dst)
}

func verifyPrincipalMatch(r *http.Request, bodyTenant string) error {
	return middleware.VerifyPrincipalMatch(r, bodyTenant)
}

func (h *EnvironmentManagementHandler) HandleInitializeProject(w http.ResponseWriter, r *http.Request) {
	var cmd contracts.InitializeProjectCommand
	if st, code, err := decodeStrictJSON(r, &cmd); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	if err := verifyPrincipalMatch(r, cmd.TenantID); err != nil {
		writeProblem(w, r, http.StatusForbidden, "TENANT_MISMATCH", err.Error())
		return
	}
	rec, err := h.svc.InitializeProject(r.Context(), cmd)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeEnvelope(w, r, http.StatusCreated, rec)
}

type tenantProjectListPayload struct {
	Items []contracts.TenantProjectRecord `json:"items"`
}

func (h *EnvironmentManagementHandler) HandleListProjects(w http.ResponseWriter, r *http.Request) {
	tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
	if err := verifyPrincipalMatch(r, tenantID); err != nil {
		writeProblem(w, r, http.StatusForbidden, "TENANT_MISMATCH", err.Error())
		return
	}
	page, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+tenantID))
	if pErr != nil {
		middleware.WriteDomainError(w, r, pErr, http.StatusBadRequest)
		return
	}
	items, err := h.svc.PageProjects(r.Context(), tenantID, page.LastID, page.Limit+1)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	paged, pageReq := middleware.FinalizeCursorPage(r, page, items, func(p contracts.TenantProjectRecord) string { return p.ID })
	writeEnvelope(w, pageReq, http.StatusOK, tenantProjectListPayload{Items: paged})
}
