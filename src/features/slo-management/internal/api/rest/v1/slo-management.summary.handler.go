/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ERROR BUDGET SUMMARY HANDLER (V.3 role 02, BR-SLO-01..05)

 1. Role:
    - GET /api/v1/slo-management/slos/{id}/budget-summary.
 2. Invariants:
    - A missing incident source answers 503, never "no incident". Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (h *SLOManagementHandler) SetIncidentLookup(lookup contracts.IncidentLookup) {
	h.incidents = lookup
}

func (h *SLOManagementHandler) SLOBudgetSummary(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.budget_summary", func(ctx context.Context) error {
		tenantID, id, err := sloSubresource(r, contracts.SuffixBudgetSummary)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		if h.incidents == nil {
			middleware.WriteApplicationProblem(w, r, sharedErrors.NewDownstreamUnavailableError("incident source is not available"))
			return nil
		}
		summary, err := h.svc.BudgetSummary(ctx, tenantID, id, h.incidents)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		w.Header().Set("Cache-Control", "no-store")
		middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, summary)
		return nil
	})
}
