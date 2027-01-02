/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT HISTORY HANDLER (V.3 role 02)

 1. Role:
    - GET history and error-budget of one SLO.
 2. Invariants:
    - Only public ids leave; large counts are strings; unknown query parameters are 400. Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	suffixHistory     = "/history"
	suffixErrorBudget = "/error-budget"
)

type evaluationView struct {
	EvaluationID       string    `json:"evaluationId"`
	ServiceName        string    `json:"serviceName"`
	TotalRequests      int64     `json:"totalRequests,string"`
	ConsumedErrors     int64     `json:"consumedErrors,string"`
	AllowableErrors    int64     `json:"allowableErrors,string"`
	SLIPpm             int64     `json:"sliPpm"`
	RemainingBudgetPpm int64     `json:"remainingBudgetPpm"`
	LowVolumeDeferred  bool      `json:"lowVolumeDeferred"`
	BudgetState        string    `json:"budgetState"`
	BurnClassification string    `json:"burnClassification"`
	EvaluatedAt        time.Time `json:"evaluatedAt"`
}

func toEvaluationView(e contracts.SLOEvaluation) evaluationView {
	return evaluationView{
		EvaluationID: e.PublicID, ServiceName: e.ServiceName, TotalRequests: e.TotalRequests, ConsumedErrors: e.ConsumedErrors,
		AllowableErrors: e.AllowableErrors, SLIPpm: e.SLIPpm, RemainingBudgetPpm: e.RemainingBudgetPpm,
		LowVolumeDeferred: e.LowVolumeDeferred, BudgetState: string(e.BudgetState),
		BurnClassification: string(e.BurnClassification), EvaluatedAt: e.EvaluatedAt.UTC(),
	}
}

func sloSubresource(r *http.Request, suffix string, allowed ...string) (string, string, error) {
	for name := range r.URL.Query() {
		if !slices.Contains(allowed, name) {
			return "", "", sharedErrors.NewValidationError("unknown query parameter").AtQuery(name)
		}
	}
	tenantID, err := resolveTenant(r, "")
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, contracts.RouteSLODefinitionsPrefix), suffix)
	return tenantID, id, err
}

func (h *SLOManagementHandler) SLOHistory(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.history", func(ctx context.Context) error {
		tenantID, id, err := sloSubresource(r, suffixHistory, "limit", "cursor")
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		page, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash(suffixHistory, id))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		items, err := h.svc.EvaluationHistory(ctx, tenantID, id, page.LastID, page.Limit+1)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		views := make([]evaluationView, 0, len(items))
		for _, e := range items {
			views = append(views, toEvaluationView(e))
		}
		paged, pageReq := middleware.FinalizeCursorPage(r.WithContext(ctx), page, views, func(v evaluationView) string { return v.EvaluationID })
		w.Header().Set("Cache-Control", "no-store")
		middleware.WriteSuccessEnvelope(w, pageReq, http.StatusOK, paged)
		return nil
	})
}

func (h *SLOManagementHandler) SLOErrorBudget(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.error_budget", func(ctx context.Context) error {
		tenantID, id, err := sloSubresource(r, suffixErrorBudget)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		latest, err := h.svc.ErrorBudget(ctx, tenantID, id)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		w.Header().Set("Cache-Control", "no-store")
		middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, toEvaluationView(*latest))
		return nil
	})
}
