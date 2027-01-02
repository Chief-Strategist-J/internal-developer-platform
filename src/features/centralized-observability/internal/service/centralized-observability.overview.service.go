/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RELIABILITY OVERVIEW SERVICE (V.3 role 10, BR-VIEW, BR-SVC)

 1. Role:
    - Saved view use cases (audited) and the service status rollup.
    - Tenant admins write tenant views; only the owner writes a private one.
 2. Invariants:
    - The degraded threshold is the SLO latency threshold, else the per-check degradedLatencyMs; none means never degraded.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *OperationsService) ListViews(ctx context.Context, who Actor, afterID string, limit int) ([]contracts.SavedView, error) {
	return s.d.Store.ListViews(ctx, who.TenantID, who.ActorID, afterID, limit)
}

func (s *OperationsService) GetView(ctx context.Context, who Actor, id string) (contracts.SavedView, error) {
	return s.d.Store.GetView(ctx, who.TenantID, who.ActorID, id)
}

func normalizeView(v contracts.SavedViewSpec) contracts.SavedViewSpec {
	if v.ServiceIDs == nil {
		v.ServiceIDs = []string{}
	}
	if v.PinnedCards == nil {
		v.PinnedCards = []string{}
	}
	return v
}

// ViewAccess is what the caller may do with views; Cap is the platform list page cap.
type ViewAccess struct {
	Admin bool
	Cap   int
}

func (s *OperationsService) CreateView(ctx context.Context, who Actor, access ViewAccess, spec contracts.SavedViewSpec) (contracts.SavedView, error) {
	if err := checkView(who, access, who.ActorID, spec); err != nil {
		return contracts.SavedView{}, err
	}
	existing, err := s.ListViews(ctx, who, "", access.Cap)
	if err != nil {
		return contracts.SavedView{}, err
	}
	if len(existing) >= access.Cap {
		return contracts.SavedView{}, sharedErrors.NewValidationError(contracts.MsgViewLimit)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return contracts.SavedView{}, err
	}
	view := contracts.SavedView{ID: id.String(), OwnerID: who.ActorID, SavedViewSpec: normalizeView(spec)}
	if err = s.audit(ctx, who, contracts.KindSavedView+"_create_requested", contracts.KindSavedView, view.ID); err != nil {
		return view, err
	}
	if err = s.d.Store.InsertView(ctx, who.TenantID, view); err != nil {
		return view, err
	}
	return s.GetView(ctx, who, view.ID)
}

func checkView(who Actor, access ViewAccess, ownerID string, spec contracts.SavedViewSpec) error {
	if err := rules.CheckView(spec); err != nil {
		return err
	}
	if len(spec.PinnedCards) > access.Cap {
		return sharedErrors.NewValidationError(contracts.MsgPinnedLimit).At("pinnedCards")
	}
	return rules.CheckViewWrite(spec.Scope, ownerID, who.ActorID, access.Admin)
}

func (s *OperationsService) writableView(ctx context.Context, who Actor, access ViewAccess, id string) (contracts.SavedView, error) {
	view, err := s.GetView(ctx, who, id)
	if err == nil {
		err = rules.CheckViewWrite(view.Scope, view.OwnerID, who.ActorID, access.Admin)
	}
	return view, err
}

// ReplaceView takes the id, expected version and new spec in next.
func (s *OperationsService) ReplaceView(ctx context.Context, who Actor, access ViewAccess, next contracts.SavedView) (contracts.SavedView, error) {
	id, expected, spec := next.ID, next.Version, next.SavedViewSpec
	view, err := s.writableView(ctx, who, access, id)
	if err != nil {
		return view, err
	}
	if err = checkView(who, access, view.OwnerID, spec); err != nil {
		return view, err
	}
	view.SavedViewSpec = normalizeView(spec)
	if err = s.audit(ctx, who, contracts.KindSavedView+"_update_requested", contracts.KindSavedView, id); err != nil {
		return view, err
	}
	if err = s.d.Store.UpdateView(ctx, who.TenantID, view, expected); err != nil {
		return view, err
	}
	return s.GetView(ctx, who, id)
}

func (s *OperationsService) DeleteView(ctx context.Context, who Actor, access ViewAccess, id string, expected int64) error {
	if _, err := s.writableView(ctx, who, access, id); err != nil {
		return err
	}
	if err := s.audit(ctx, who, contracts.KindSavedView+"_delete_requested", contracts.KindSavedView, id); err != nil {
		return err
	}
	return s.d.Store.DeleteView(ctx, who.TenantID, id, expected)
}

func (s *OperationsService) threshold(ctx context.Context, tenantID string, sample contracts.ServiceSample) (*int, error) {
	ms, err := s.d.Thresholds.LatencyThresholdMs(ctx, tenantID, sample.Name)
	if err != nil {
		return nil, err
	}
	if ms > 0 {
		return &ms, nil
	}
	return sample.DegradedLatencyMs, nil
}

func (s *OperationsService) ServiceStatus(ctx context.Context, tenantID string) (contracts.ServiceStatusReport, error) {
	now, window := time.Now().UTC(), s.d.Settings.StatusWindow
	report := contracts.ServiceStatusReport{AsOf: now, WindowSeconds: int(window.Seconds()), Services: []contracts.ServiceStatus{}}
	samples, err := s.d.Store.ServiceSamples(ctx, tenantID, now.Add(-window))
	if err != nil {
		return report, err
	}
	for _, sample := range samples {
		limit, err := s.threshold(ctx, tenantID, sample)
		if err != nil {
			return report, err
		}
		addService(&report, rules.ClassifyService(sample, limit, now))
	}
	rules.SortWorstFirst(report.Services)
	return report, nil
}

func addService(report *contracts.ServiceStatusReport, status contracts.ServiceStatus) {
	report.Services = append(report.Services, status)
	report.Total++
	if status.State == contracts.ServiceOperational {
		report.Operational++
	}
	if current := report.CheckIntervalSeconds; current == nil || status.CheckIntervalSeconds < *current {
		report.CheckIntervalSeconds = &status.CheckIntervalSeconds
	}
}
