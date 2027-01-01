/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD COST & BUDGET APPLICATION SERVICE (CA-20..22)

 1. Role:
    - Orchestrates the 11 /api/v1/cloud-costs/* operations: multi-dimensional spend aggregations,
    daily/monthly trends, bounded forecasts, and optimistic-locked budget CRUD.
 2. Invariants:
    - Zero goroutines, zero direct time.Now calls (clock and IDs injected).
    - Every function <= 30 lines, <= 5 parameters, zero inline comments below header.
*/
package service

import (
	"context"
	stderrors "errors"
	"sort"
	"strings"
	"time"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/features/cost-allocation/internal/domain/rules"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type CloudCostConfigValues struct {
	MaxTrendPoints     int
	DefaultGranularity string
	ForecastDefaultDay int
	ForecastMaxDays    int
	ForecastConfidence int
	ForecastBandPct    int
	DefaultCurrency    string
	BudgetLimits       rules.BudgetRuleLimits
}

type CloudCostService struct {
	repo    ports.CloudCostRepositoryPort
	billing ports.CloudBillingExportPort
	cfg     CloudCostConfigValues
	now     func() time.Time
	newID   func(prefix string) string
}

func NewCloudCostService(repo ports.CloudCostRepositoryPort, billing ports.CloudBillingExportPort, cfg CloudCostConfigValues, now func() time.Time, newID func(string) string) *CloudCostService {
	return &CloudCostService{repo: repo, billing: billing, cfg: cfg, now: now, newID: newID}
}

func dateWindow(ctx context.Context, from, to string) (start, end time.Time, err error) {
	err = domainSpan(ctx, "parse_date_window", func() (e error) {
		start, end, e = rules.ParseDateWindow(from, to)
		return e
	})
	return start, end, err
}

func (s *CloudCostService) loadRecords(ctx context.Context, tenantID, from, to, provider string) ([]contracts.CloudCostRecord, error) {
	if err := domainSpan(ctx, "validate_provider_filter", func() error { return rules.ValidateProviderFilter(provider) }); err != nil {
		return nil, err
	}
	recs, err := s.repo.ListCloudCostRecords(ctx, tenantID, from, to, provider)
	if err != nil {
		return nil, mapCloudPortErr(err)
	}
	if len(recs) == 0 && s.billing != nil {
		live, bErr := s.billing.FetchCloudCostRecords(ctx, tenantID, from, to, provider)
		if bErr != nil {
			instrument.Log(ctx, observability.LogLevelWarn, "billing export unavailable, serving stored records", observability.String("error", bErr.Error()))
		} else if len(live) > 0 {
			recs = live
		}
	}
	return recs, nil
}

func (s *CloudCostService) GetOverview(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) (contracts.CloudCostOverview, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_cloud_overview", func(ctx context.Context) (contracts.CloudCostOverview, error) {
		return s.getOverview(ctx, tenantID, filter)
	})
}

func (s *CloudCostService) getOverview(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) (contracts.CloudCostOverview, error) {
	fromT, toT, err := dateWindow(ctx, filter.From, filter.To)
	if err != nil {
		return contracts.CloudCostOverview{}, err
	}
	recs, err := s.loadRecords(ctx, tenantID, filter.From, filter.To, filter.Provider)
	if err != nil {
		return contracts.CloudCostOverview{}, err
	}
	prevTo := fromT.AddDate(0, 0, -1)
	prevFrom := prevTo.Add(-toT.Sub(fromT))
	prevRecs, pErr := s.loadRecords(ctx, tenantID, prevFrom.Format("2006-01-02"), prevTo.Format("2006-01-02"), filter.Provider)
	if pErr != nil {
		return contracts.CloudCostOverview{}, pErr
	}
	return s.assembleOverview(tenantID, filter, recs, prevRecs), nil
}

func (s *CloudCostService) assembleOverview(tenantID string, filter contracts.CloudCostFilter, recs, prevRecs []contracts.CloudCostRecord) contracts.CloudCostOverview {
	curTotal, prevTotal, byProv := sumByProvider(recs), sumTotalMinor(prevRecs), providerTotals(recs, s.cfg.DefaultCurrency)
	pct := 0.0
	if prevTotal > 0 {
		pct = float64(curTotal-prevTotal) * 100.0 / float64(prevTotal)
	}
	return contracts.CloudCostOverview{
		TenantID:           tenantID,
		Period:             contracts.CostPeriod{From: filter.From, To: filter.To},
		Currency:           s.cfg.DefaultCurrency,
		TotalCost:          rules.FormatMinorAsMoney(curTotal, s.cfg.DefaultCurrency),
		PreviousPeriodCost: rules.FormatMinorAsMoney(prevTotal, s.cfg.DefaultCurrency),
		ChangePercent:      pct,
		ByProvider:         byProv,
		DataFreshness:      s.computeFreshness(recs),
	}
}

func (s *CloudCostService) ListByAccount(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) ([]contracts.CloudCostByAccount, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_cloud_by_account", func(ctx context.Context) ([]contracts.CloudCostByAccount, error) {
		return s.listByAccount(ctx, tenantID, filter)
	})
}

func (s *CloudCostService) listByAccount(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) ([]contracts.CloudCostByAccount, error) {
	if _, _, err := dateWindow(ctx, filter.From, filter.To); err != nil {
		return nil, err
	}
	recs, err := s.loadRecords(ctx, tenantID, filter.From, filter.To, filter.Provider)
	if err != nil {
		return nil, err
	}
	grouped := map[string]contracts.CloudCostByAccount{}
	totals := map[string]int64{}
	for _, r := range recs {
		k := r.Provider + "|" + r.AccountID
		grouped[k] = contracts.CloudCostByAccount{TenantID: tenantID, Provider: r.Provider, AccountID: r.AccountID, ConnectionID: r.ConnectionID}
		totals[k] += r.CostMinor
	}
	return finalizeAccountGroups(grouped, totals, s.cfg.DefaultCurrency), nil
}

func finalizeAccountGroups(grouped map[string]contracts.CloudCostByAccount, totals map[string]int64, cur string) []contracts.CloudCostByAccount {
	keys := sortedKeys(totals)
	out := make([]contracts.CloudCostByAccount, 0, len(keys))
	for _, k := range keys {
		it := grouped[k]
		it.Cost = rules.FormatMinorAsMoney(totals[k], cur)
		out = append(out, it)
	}
	return out
}

func (s *CloudCostService) ListByProject(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) ([]contracts.CloudCostByProject, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_cloud_by_project", func(ctx context.Context) ([]contracts.CloudCostByProject, error) {
		return s.listByProject(ctx, tenantID, filter)
	})
}

func (s *CloudCostService) listByProject(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) ([]contracts.CloudCostByProject, error) {
	if _, _, err := dateWindow(ctx, filter.From, filter.To); err != nil {
		return nil, err
	}
	recs, err := s.loadRecords(ctx, tenantID, filter.From, filter.To, filter.Provider)
	if err != nil {
		return nil, err
	}
	names, totals := map[string]string{}, map[string]int64{}
	for _, r := range recs {
		if filter.ProjectID != "" && r.ProjectID != filter.ProjectID {
			continue
		}
		if r.ProjectID != "" {
			names[r.ProjectID] = r.ProjectName
			totals[r.ProjectID] += r.CostMinor
		}
	}
	return finalizeProjectGroups(tenantID, names, totals, s.cfg.DefaultCurrency), nil
}

func finalizeProjectGroups(tenantID string, names map[string]string, totals map[string]int64, cur string) []contracts.CloudCostByProject {
	keys := sortedKeys(totals)
	out := make([]contracts.CloudCostByProject, 0, len(keys))
	for _, k := range keys {
		name := names[k]
		if name == "" {
			name = k
		}
		out = append(out, contracts.CloudCostByProject{TenantID: tenantID, ProjectID: k, ProjectName: name, Cost: rules.FormatMinorAsMoney(totals[k], cur)})
	}
	return out
}

func (s *CloudCostService) ListByResource(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) ([]contracts.CloudCostByResource, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_cloud_by_resource", func(ctx context.Context) ([]contracts.CloudCostByResource, error) {
		return s.listByResource(ctx, tenantID, filter)
	})
}

func (s *CloudCostService) listByResource(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) ([]contracts.CloudCostByResource, error) {
	if _, _, err := dateWindow(ctx, filter.From, filter.To); err != nil {
		return nil, err
	}
	recs, err := s.loadRecords(ctx, tenantID, filter.From, filter.To, filter.Provider)
	if err != nil {
		return nil, err
	}
	return groupByResource(tenantID, filter, recs, s.cfg.DefaultCurrency), nil
}

func groupByResource(tenantID string, filter contracts.CloudCostFilter, recs []contracts.CloudCostRecord, cur string) []contracts.CloudCostByResource {
	grouped, totals := map[string]contracts.CloudCostByResource{}, map[string]int64{}
	for _, r := range recs {
		if (filter.ProjectID != "" && r.ProjectID != filter.ProjectID) || (filter.ResourceType != "" && r.ResourceType != filter.ResourceType) || r.ProviderResourceID == "" {
			continue
		}
		k := r.Provider + "|" + r.ProviderResourceID
		grouped[k] = contracts.CloudCostByResource{TenantID: tenantID, ResourceID: r.ResourceID, ProviderResourceID: r.ProviderResourceID, ResourceType: r.ResourceType, Provider: r.Provider, ProjectID: r.ProjectID}
		totals[k] += r.CostMinor
	}
	keys := sortedKeys(totals)
	out := make([]contracts.CloudCostByResource, 0, len(keys))
	for _, k := range keys {
		it := grouped[k]
		it.Cost = rules.FormatMinorAsMoney(totals[k], cur)
		out = append(out, it)
	}
	return out
}

func (s *CloudCostService) ListByService(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) ([]contracts.CloudCostByService, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_cloud_by_service", func(ctx context.Context) ([]contracts.CloudCostByService, error) {
		return s.listByService(ctx, tenantID, filter)
	})
}

func (s *CloudCostService) listByService(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) ([]contracts.CloudCostByService, error) {
	if _, _, err := dateWindow(ctx, filter.From, filter.To); err != nil {
		return nil, err
	}
	recs, err := s.loadRecords(ctx, tenantID, filter.From, filter.To, filter.Provider)
	if err != nil {
		return nil, err
	}
	grouped, totals := map[string]contracts.CloudCostByService{}, map[string]int64{}
	for _, r := range recs {
		if r.ServiceName == "" {
			continue
		}
		k := r.Provider + "|" + r.ServiceName
		grouped[k] = contracts.CloudCostByService{TenantID: tenantID, Provider: r.Provider, ServiceName: r.ServiceName}
		totals[k] += r.CostMinor
	}
	return finalizeServiceGroups(grouped, totals, s.cfg.DefaultCurrency), nil
}

func finalizeServiceGroups(grouped map[string]contracts.CloudCostByService, totals map[string]int64, cur string) []contracts.CloudCostByService {
	keys := sortedKeys(totals)
	out := make([]contracts.CloudCostByService, 0, len(keys))
	for _, k := range keys {
		it := grouped[k]
		it.Cost = rules.FormatMinorAsMoney(totals[k], cur)
		out = append(out, it)
	}
	return out
}

func (s *CloudCostService) GetTrend(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) (contracts.CloudCostTrend, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_cloud_trend", func(ctx context.Context) (contracts.CloudCostTrend, error) {
		return s.getTrend(ctx, tenantID, filter)
	})
}

func (s *CloudCostService) getTrend(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) (contracts.CloudCostTrend, error) {
	if _, _, err := dateWindow(ctx, filter.From, filter.To); err != nil {
		return contracts.CloudCostTrend{}, err
	}
	var gran string
	err := domainSpan(ctx, "validate_trend_granularity", func() (e error) {
		gran, e = rules.ValidateTrendGranularity(filter.Granularity, s.cfg.DefaultGranularity)
		return e
	})
	if err != nil {
		return contracts.CloudCostTrend{}, err
	}
	recs, err := s.loadRecords(ctx, tenantID, filter.From, filter.To, filter.Provider)
	if err != nil {
		return contracts.CloudCostTrend{}, err
	}
	pts := buildTrendPoints(recs, gran, filter.ProjectID, s.cfg.DefaultCurrency, s.cfg.MaxTrendPoints)
	return contracts.CloudCostTrend{TenantID: tenantID, Period: contracts.CostPeriod{From: filter.From, To: filter.To}, Granularity: gran, Currency: s.cfg.DefaultCurrency, Points: pts, DataFreshness: s.computeFreshness(recs)}, nil
}

func buildTrendPoints(recs []contracts.CloudCostRecord, gran, projectID, cur string, maxPts int) []contracts.CloudCostTrendPoint {
	totals := map[string]int64{}
	for _, r := range recs {
		if projectID != "" && r.ProjectID != projectID {
			continue
		}
		bucket := r.UsageDate
		if gran == contracts.GranularityMonthly && len(bucket) >= 7 {
			bucket = bucket[:7] + "-01"
		}
		totals[bucket] += r.CostMinor
	}
	keys := sortedKeys(totals)
	if maxPts > 0 && len(keys) > maxPts {
		keys = keys[:maxPts]
	}
	pts := make([]contracts.CloudCostTrendPoint, 0, len(keys))
	for _, k := range keys {
		pts = append(pts, contracts.CloudCostTrendPoint{PeriodStart: k, Cost: rules.FormatMinorAsMoney(totals[k], cur)})
	}
	return pts
}

func (s *CloudCostService) GetForecast(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) (contracts.CloudCostForecast, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_cloud_forecast", func(ctx context.Context) (contracts.CloudCostForecast, error) {
		return s.getForecast(ctx, tenantID, filter)
	})
}

func (s *CloudCostService) getForecast(ctx context.Context, tenantID string, filter contracts.CloudCostFilter) (contracts.CloudCostForecast, error) {
	days := filter.HorizonDays
	if days <= 0 {
		days = s.cfg.ForecastDefaultDay
	}
	today := s.now().UTC()
	histFrom := today.AddDate(0, 0, -days).Format("2006-01-02")
	histTo := today.Format("2006-01-02")
	recs, err := s.loadRecords(ctx, tenantID, histFrom, histTo, filter.Provider)
	if err != nil {
		return contracts.CloudCostForecast{}, err
	}
	avgDaily := sumFilteredMinor(recs, filter.ProjectID) / int64(max(days, 1))
	pts := buildForecastPoints(today, days, avgDaily, s.cfg.ForecastBandPct, s.cfg.DefaultCurrency)
	return contracts.CloudCostForecast{TenantID: tenantID, HorizonDays: days, Method: contracts.ForecastLinearTrend, Currency: s.cfg.DefaultCurrency, ConfidencePercent: s.cfg.ForecastConfidence, Points: pts, DataFreshness: s.computeFreshness(recs)}, nil
}

func buildForecastPoints(start time.Time, days int, avgDaily int64, bandPct int, cur string) []contracts.CloudCostForecastPoint {
	pts := make([]contracts.CloudCostForecastPoint, 0, days)
	low, high := (avgDaily*int64(100-bandPct))/100, (avgDaily*int64(100+bandPct))/100
	for i := 1; i <= days; i++ {
		d := start.AddDate(0, 0, i).Format("2006-01-02")
		pts = append(pts, contracts.CloudCostForecastPoint{
			PeriodStart:  d,
			ForecastCost: rules.FormatMinorAsMoney(avgDaily, cur),
			LowerBound:   rules.FormatMinorAsMoney(low, cur),
			UpperBound:   rules.FormatMinorAsMoney(high, cur),
		})
	}
	return pts
}

func (s *CloudCostService) ListBudgets(ctx context.Context, tenantID, status string) ([]contracts.CloudBudget, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_budgets", func(ctx context.Context) ([]contracts.CloudBudget, error) {
		return s.listBudgets(ctx, tenantID, status)
	})
}

func (s *CloudCostService) listBudgets(ctx context.Context, tenantID, status string) ([]contracts.CloudBudget, error) {
	recs, err := s.repo.ListCloudBudgets(ctx, tenantID, strings.TrimSpace(status))
	if err != nil {
		return nil, mapCloudPortErr(err)
	}
	out := make([]contracts.CloudBudget, 0, len(recs))
	for _, rec := range recs {
		out = append(out, toCloudBudget(rec))
	}
	return out, nil
}

func (s *CloudCostService) CreateBudget(ctx context.Context, tenantID string, req contracts.CreateBudgetRequest) (contracts.CloudBudget, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"create_budget", func(ctx context.Context) (contracts.CloudBudget, error) {
		return s.createBudget(ctx, tenantID, req)
	})
}

func (s *CloudCostService) createBudget(ctx context.Context, tenantID string, req contracts.CreateBudgetRequest) (contracts.CloudBudget, error) {
	var amtMinor int64
	err := domainSpan(ctx, "validate_create_budget", func() (e error) {
		amtMinor, e = rules.ValidateCreateBudget(req, s.cfg.BudgetLimits)
		return e
	})
	if err != nil {
		return contracts.CloudBudget{}, err
	}
	nowISO := s.now().UTC().Format(time.RFC3339)
	rec := contracts.BudgetRecord{
		TenantID: tenantID, BudgetID: s.newID("cbud_"), Name: strings.TrimSpace(req.Name),
		Scope: req.Scope, AmountMinor: amtMinor, Currency: req.Amount.Currency, Period: req.Period,
		Thresholds: req.Thresholds, NotificationChannels: nonNilChannels(req.NotificationChannels),
		Status: contracts.BudgetStatusOK, LastEvaluatedAt: nowISO,
	}
	saved, cErr := s.repo.CreateCloudBudget(ctx, rec)
	if cErr != nil {
		return contracts.CloudBudget{}, mapCloudPortErr(cErr)
	}
	return toCloudBudget(saved), nil
}

func (s *CloudCostService) UpdateBudget(ctx context.Context, tenantID, budgetID string, expectedVersion int64, req contracts.UpdateBudgetRequest) (contracts.CloudBudget, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"update_budget", func(ctx context.Context) (contracts.CloudBudget, error) {
		return s.updateBudget(ctx, tenantID, budgetID, expectedVersion, req)
	})
}

func patchBudget(ctx context.Context, cur contracts.BudgetRecord, req contracts.UpdateBudgetRequest, lim rules.BudgetRuleLimits) (next contracts.BudgetRecord, err error) {
	err = domainSpan(ctx, "apply_budget_patch", func() (e error) {
		if next, e = rules.ApplyBudgetPatch(cur, req, lim); e == nil {
			next.Status = rules.ComputeBudgetStatus(next.AmountMinor, next.CurrentSpendMinor, next.Thresholds)
		}
		return e
	})
	return next, err
}

func (s *CloudCostService) updateBudget(ctx context.Context, tenantID, budgetID string, expectedVersion int64, req contracts.UpdateBudgetRequest) (contracts.CloudBudget, error) {
	if !rules.ValidateBudgetID(budgetID) {
		return contracts.CloudBudget{}, errors.NewValidationError("invalid budgetId").At("budgetId")
	}
	cur, err := s.repo.GetCloudBudget(ctx, tenantID, budgetID)
	if err != nil {
		return contracts.CloudBudget{}, mapCloudPortErr(err)
	}
	if cur.Version != expectedVersion {
		return contracts.CloudBudget{}, errors.NewPreconditionFailedError("If-Match version does not match current budget version")
	}
	next, pErr := patchBudget(ctx, cur, req, s.cfg.BudgetLimits)
	if pErr != nil {
		return contracts.CloudBudget{}, pErr
	}
	saved, uErr := s.repo.UpdateCloudBudget(ctx, next, expectedVersion)
	if uErr != nil {
		return contracts.CloudBudget{}, mapCloudPortErr(uErr)
	}
	return toCloudBudget(saved), nil
}

func (s *CloudCostService) DeleteBudget(ctx context.Context, tenantID, budgetID string, expectedVersion int64) error {
	return instrument.Span(ctx, contracts.SpanServicePrefix+"delete_budget", func(ctx context.Context) error {
		return s.deleteBudget(ctx, tenantID, budgetID, expectedVersion)
	})
}

func (s *CloudCostService) deleteBudget(ctx context.Context, tenantID, budgetID string, expectedVersion int64) error {
	if !rules.ValidateBudgetID(budgetID) {
		return errors.NewValidationError("invalid budgetId").At("budgetId")
	}
	cur, err := s.repo.GetCloudBudget(ctx, tenantID, budgetID)
	if err != nil {
		return mapCloudPortErr(err)
	}
	if cur.Version != expectedVersion {
		return errors.NewPreconditionFailedError("If-Match version does not match current budget version")
	}
	return mapCloudPortErr(s.repo.DeleteCloudBudget(ctx, tenantID, budgetID, expectedVersion))
}

func toCloudBudget(rec contracts.BudgetRecord) contracts.CloudBudget {
	return contracts.CloudBudget{
		TenantID: rec.TenantID, BudgetID: rec.BudgetID, Name: rec.Name, Scope: rec.Scope,
		Amount: rules.FormatMinorAsMoney(rec.AmountMinor, rec.Currency), Period: rec.Period,
		Thresholds: rec.Thresholds, NotificationChannels: nonNilChannels(rec.NotificationChannels),
		Status: rec.Status, CurrentSpend: rules.FormatMinorAsMoney(rec.CurrentSpendMinor, rec.Currency),
		LastEvaluatedAt: rec.LastEvaluatedAt, Version: rec.Version, CreatedAt: rec.CreatedAt, UpdatedAt: rec.UpdatedAt,
	}
}

func (s *CloudCostService) computeFreshness(recs []contracts.CloudCostRecord) contracts.DataFreshness {
	latest, hasAWS, hasGCP := s.now().UTC().Format(time.RFC3339), false, false
	for _, r := range recs {
		if r.LastBillingExportAt > latest || len(recs) > 0 && latest == s.now().UTC().Format(time.RFC3339) {
			latest = r.LastBillingExportAt
		}
		hasAWS = hasAWS || r.Provider == "AWS"
		hasGCP = hasGCP || r.Provider == "GCP"
	}
	src := contracts.ExportSourceGCP
	if hasAWS && hasGCP {
		src = contracts.ExportSourceBoth
	} else if hasAWS {
		src = contracts.ExportSourceAWSCUR
	}
	return contracts.DataFreshness{LastBillingExportAt: latest, Source: src}
}

func sumByProvider(recs []contracts.CloudCostRecord) int64 {
	return sumTotalMinor(recs)
}

func sumTotalMinor(recs []contracts.CloudCostRecord) int64 {
	total := int64(0)
	for _, r := range recs {
		total += r.CostMinor
	}
	return total
}

func sumFilteredMinor(recs []contracts.CloudCostRecord, projectID string) int64 {
	total := int64(0)
	for _, r := range recs {
		if projectID == "" || r.ProjectID == projectID {
			total += r.CostMinor
		}
	}
	return total
}

func providerTotals(recs []contracts.CloudCostRecord, cur string) []contracts.ProviderCost {
	totals := map[string]int64{}
	for _, r := range recs {
		totals[r.Provider] += r.CostMinor
	}
	keys := sortedKeys(totals)
	out := make([]contracts.ProviderCost, 0, len(keys))
	for _, k := range keys {
		out = append(out, contracts.ProviderCost{Provider: k, Cost: rules.FormatMinorAsMoney(totals[k], cur)})
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func nonNilChannels(in []contracts.BudgetNotificationChannel) []contracts.BudgetNotificationChannel {
	if in == nil {
		return []contracts.BudgetNotificationChannel{}
	}
	return in
}

func mapCloudPortErr(err error) error {
	if err == nil {
		return nil
	}
	var appErr *errors.ApplicationError
	if stderrors.As(err, &appErr) {
		return err
	}
	var portErr *kernel.PortError
	if !stderrors.As(err, &portErr) {
		return errors.NewInternalError("cloud cost failure", err)
	}
	switch portErr.Kind {
	case kernel.PortErrorNotFound:
		return errors.NewNotFoundError(portErr.Message)
	case kernel.PortErrorConflict:
		return errors.NewConflictError(portErr.Message)
	case kernel.PortErrorUnavailable:
		return errors.NewDownstreamUnavailableError(portErr.Message)
	}
	return errors.NewInternalError("cloud cost failure", err)
}
