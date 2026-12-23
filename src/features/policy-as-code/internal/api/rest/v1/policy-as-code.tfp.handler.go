/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY-AS-CODE TFP REST HANDLER (V.3 role 02)

 1. Role:
    - Exposes POST /api/v1/terraform/plans/{planId}/policy-check behind RBAC and idempotency.
 2. Invariants:
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below header.
*/
package restv1

import (
	"net/http"
	"strings"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	appErrors "internal-developer-platform/src/shared/errors"
)

func (h *PolicyAsCodeHandler) CheckTerraformPlan(w http.ResponseWriter, r *http.Request) {
	if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusForbidden)
		return
	}
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil || strings.TrimSpace(sub.TenantID) == "" {
		middleware.WriteDomainError(w, r, appErrors.NewUnauthorizedError("authenticated tenant context is required"), http.StatusUnauthorized)
		return
	}
	out, err := h.service.CheckTerraformPlanPolicies(r.Context(), sub.TenantID, r.PathValue("planId"))
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}
