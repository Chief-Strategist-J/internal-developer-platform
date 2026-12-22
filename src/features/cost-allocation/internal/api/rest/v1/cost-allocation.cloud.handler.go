/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD COST & BUDGET REST HANDLER (CA-20, AP-01..88)

 1. Role:
    - Handles all 11 /api/v1/cloud-costs/* endpoints with strict JSON decoding, verified principal tenancy,
    bounded cursor pagination (400 when limit > max), and ETag/If-Match optimistic locking on budgets.
 2. Invariants:
    - Tenant always comes from verified principal context; query/header mismatches return 403/401.
    - Every function <= 30 lines total, <= 5 parameters, zero inline comments below header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/features/cost-allocation/internal/domain/rules"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/errors"
)

type CloudCostHandler struct {
	svc             contracts.CloudCostServicePort
	forecastDefDays int
	forecastMaxDays int
}

func NewCloudCostHandler(svc contracts.CloudCostServicePort, forecastDefDays, forecastMaxDays int) *CloudCostHandler {
	return &CloudCostHandler{svc: svc, forecastDefDays: forecastDefDays, forecastMaxDays: forecastMaxDays}
}

func requireCostTenant(w http.ResponseWriter, r *http.Request) (string, bool) {
	if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
		writeFailure(r.Context(), w, r, failureSpec{err: err})
		return "", false
	}
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil || sub.TenantID == "" {
		writeFailure(r.Context(), w, r, failureSpec{err: errors.NewUnauthorizedError("a verified tenant principal is required")})
		return "", false
	}
	return sub.TenantID, true
}

func filterFromQuery(r *http.Request) contracts.CloudCostFilter {
	q := r.URL.Query()
	return contracts.CloudCostFilter{
		From:         q.Get("from"),
		To:           q.Get("to"),
		Provider:     q.Get("provider"),
		ProjectID:    q.Get("projectId"),
		ResourceType: q.Get("resourceType"),
		Granularity:  q.Get("granularity"),
	}
}

func (h *CloudCostHandler) HandleGetOverview(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := requireCostTenant(w, r)
	if !ok {
		return
	}
	res, err := h.svc.GetOverview(r.Context(), tenantID, filterFromQuery(r))
	_ = finish(r.Context(), w, r, res, err)
}

func (h *CloudCostHandler) HandleListByAccount(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := requireCostTenant(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListByAccount(r.Context(), tenantID, filterFromQuery(r))
	if err != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: err})
		return
	}
	writePagedCloudList(w, r, items, func(it contracts.CloudCostByAccount) string { return it.Provider + ":" + it.AccountID })
}

func (h *CloudCostHandler) HandleListByProject(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := requireCostTenant(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListByProject(r.Context(), tenantID, filterFromQuery(r))
	if err != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: err})
		return
	}
	writePagedCloudList(w, r, items, func(it contracts.CloudCostByProject) string { return it.ProjectID })
}

func (h *CloudCostHandler) HandleListByResource(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := requireCostTenant(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListByResource(r.Context(), tenantID, filterFromQuery(r))
	if err != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: err})
		return
	}
	writePagedCloudList(w, r, items, func(it contracts.CloudCostByResource) string { return it.Provider + ":" + it.ProviderResourceID })
}

func (h *CloudCostHandler) HandleListByService(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := requireCostTenant(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListByService(r.Context(), tenantID, filterFromQuery(r))
	if err != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: err})
		return
	}
	writePagedCloudList(w, r, items, func(it contracts.CloudCostByService) string { return it.Provider + ":" + it.ServiceName })
}

func (h *CloudCostHandler) HandleGetTrend(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := requireCostTenant(w, r)
	if !ok {
		return
	}
	res, err := h.svc.GetTrend(r.Context(), tenantID, filterFromQuery(r))
	_ = finish(r.Context(), w, r, res, err)
}

func (h *CloudCostHandler) HandleGetForecast(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := requireCostTenant(w, r)
	if !ok {
		return
	}
	days, pErr := rules.ParseForecastHorizon(r.URL.Query().Get("horizonDays"), h.forecastDefDays, h.forecastMaxDays)
	if pErr != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: pErr})
		return
	}
	filter := filterFromQuery(r)
	filter.HorizonDays = days
	res, err := h.svc.GetForecast(r.Context(), tenantID, filter)
	_ = finish(r.Context(), w, r, res, err)
}

func (h *CloudCostHandler) HandleListBudgets(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := requireCostTenant(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListBudgets(r.Context(), tenantID, r.URL.Query().Get("status"))
	if err != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: err})
		return
	}
	writePagedCloudList(w, r, items, func(it contracts.CloudBudget) string { return it.BudgetID })
}

func (h *CloudCostHandler) HandleCreateBudget(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := requireCostTenant(w, r)
	if !ok {
		return
	}
	var req contracts.CreateBudgetRequest
	if status, code, dErr := middleware.DecodeStrictJSON(r, &req); dErr != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: dErr, code: code, status: status})
		return
	}
	res, err := h.svc.CreateBudget(r.Context(), tenantID, req)
	if err != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: err})
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusCreated, res, res.Version)
}

func (h *CloudCostHandler) HandleUpdateBudget(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := requireCostTenant(w, r)
	if !ok {
		return
	}
	ver, vErr := rules.ParseBudgetIfMatch(r.Header.Get("If-Match"))
	if vErr != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: vErr})
		return
	}
	var req contracts.UpdateBudgetRequest
	if status, code, dErr := middleware.DecodeStrictJSON(r, &req); dErr != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: dErr, code: code, status: status})
		return
	}
	res, err := h.svc.UpdateBudget(r.Context(), tenantID, r.PathValue("budgetId"), ver, req)
	if err != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: err})
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, res, res.Version)
}

func (h *CloudCostHandler) HandleDeleteBudget(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := requireCostTenant(w, r)
	if !ok {
		return
	}
	ver, vErr := rules.ParseBudgetIfMatch(r.Header.Get("If-Match"))
	if vErr != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: vErr})
		return
	}
	if err := h.svc.DeleteBudget(r.Context(), tenantID, r.PathValue("budgetId"), ver); err != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: err})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writePagedCloudList[T any](w http.ResponseWriter, r *http.Request, items []T, idFn func(T) string) {
	q := r.URL.Query()
	hash := middleware.BuildFilterHash(q.Get("from"), q.Get("to"), q.Get("provider"), q.Get("projectId"), q.Get("resourceType"), q.Get("status"))
	paged, wrapped, err := middleware.PaginateSlice(r, items, idFn, hash)
	if err != nil {
		_ = writeFailure(r.Context(), w, r, failureSpec{err: err})
		return
	}
	writeSuccess(r.Context(), w, wrapped, http.StatusOK, contracts.CloudPageEnvelope[T]{Items: paged})
}
