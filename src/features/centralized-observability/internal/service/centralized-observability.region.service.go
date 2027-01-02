/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PROBE REGION SERVICE (V.3 role 10, BR-REG-01..04)

 1. Role:
    - Region registration, the platform to region probe calls and the region summary.
 2. Invariants:
    - The secret lives in the secret store; a region that does not answer records nothing and turns OFFLINE. Zero inline comments below this header.
*/
package service

import (
	"context"
	"golang.org/x/sync/errgroup"
	"slices"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type probeTarget struct {
	tenantID, checkID string
	request           contracts.ProbeRequest
}

func (s *OperationsService) listRegions(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.ProbeRegion, error) {
	return s.d.Store.Regions(ctx, tenantID, afterID, limit)
}

func (s *OperationsService) createRegion(ctx context.Context, who Actor, limit int, spec contracts.ProbeRegionSpec) (contracts.ProbeRegion, error) {
	var none contracts.ProbeRegion
	if err := rules.CheckRegion(spec); err != nil {
		return none, err
	}
	if err := s.roomForRegion(ctx, who.TenantID, limit, spec.Code); err != nil {
		return none, err
	}
	id, err := newPublicID(contracts.RegionPublicIDPrefix)
	if err != nil {
		return none, err
	}
	return s.storeRegion(ctx, who, limit, contracts.ProbeRegion{ID: id, ProbeRegionSpec: spec})
}

func (s *OperationsService) roomForRegion(ctx context.Context, tenantID string, limit int, code string) error {
	existing, err := s.d.Store.Regions(ctx, tenantID, "", limit)
	if err != nil {
		return err
	}
	if len(existing) >= limit {
		return sharedErrors.NewPlanLimitReachedError("DM-30", contracts.MsgRegionLimit)
	}
	if slices.ContainsFunc(existing, func(r contracts.ProbeRegion) bool { return r.Code == code }) {
		return sharedErrors.NewConflictError(contracts.MsgRegionExists)
	}
	return nil
}

func (s *OperationsService) storeRegion(ctx context.Context, who Actor, limit int, region contracts.ProbeRegion) (contracts.ProbeRegion, error) {
	var none contracts.ProbeRegion
	var err error
	if region.SecretRef, err = s.d.Secrets.Store(ctx, who.TenantID, contracts.KindProbeRegion+"-"+region.ID, region.Secret); err != nil {
		return none, err
	}
	region.Secret = ""
	created := entry(who, contracts.KindProbeRegion+"_create_requested", contracts.KindProbeRegion, region.ID)
	if err = s.d.Store.InsertRegion(ctx, who.TenantID, region, limit, created); err != nil {
		if revoke := s.d.Secrets.Revoke(ctx, who.TenantID, region.SecretRef); revoke != nil {
			instrument.Log(ctx, observability.LogLevelWarn, "region secret was not revoked", observability.Field{Key: "id", Value: region.ID})
		}
		return none, err
	}
	return s.d.Store.Region(ctx, who.TenantID, region.ID)
}

func (s *OperationsService) deleteRegion(ctx context.Context, who Actor, id string, expected int64) error {
	region, err := s.d.Store.Region(ctx, who.TenantID, id)
	if err != nil {
		return err
	}
	deleted := entry(who, contracts.KindProbeRegion+"_delete_requested", contracts.KindProbeRegion, id)
	if err = s.d.Store.DeleteRegion(ctx, who.TenantID, id, expected, deleted); err != nil {
		return err
	}
	return s.d.Secrets.Revoke(ctx, who.TenantID, region.SecretRef)
}

func (s *OperationsService) callRegion(ctx context.Context, tenantID string, region contracts.ProbeRegion, request contracts.ProbeRequest) (contracts.ProbeResponse, error) {
	secret, err := s.d.Secrets.Reveal(ctx, tenantID, region.SecretRef)
	if err != nil {
		return contracts.ProbeResponse{}, err
	}
	return s.d.Regions.Probe(ctx, region.EndpointURL, secret, request)
}

func (s *OperationsService) probeRegions(ctx context.Context, tenantID, checkID string, spec contracts.HealthCheckSpec) {
	if spec.Type != contracts.CheckHTTP && spec.Type != contracts.CheckTCP {
		return
	}
	warn := func(id string) {
		instrument.Log(ctx, observability.LogLevelWarn, "region probe was not recorded", observability.Field{Key: "region", Value: id}, observability.Field{Key: "id", Value: checkID})
	}
	regions, err := s.d.Store.Regions(ctx, tenantID, "", s.d.Settings.WorkerBatch)
	if err != nil {
		warn("")
		return
	}
	request := contracts.ProbeRequest{Type: spec.Type, Target: spec.Target, TimeoutSeconds: spec.TimeoutSeconds}
	var wait errgroup.Group
	for _, region := range regions {
		wait.Go(func() error {
			if err := s.probeRegion(ctx, probeTarget{tenantID, checkID, request}, region); err != nil {
				warn(region.ID)
			}
			return nil
		})
	}
	_ = wait.Wait()
}

func (s *OperationsService) probeRegion(ctx context.Context, target probeTarget, region contracts.ProbeRegion) error {
	response, err := s.callRegion(ctx, target.tenantID, region, target.request)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	keep := now.Add(-max(s.d.Settings.ResultRetention, contracts.RegionBaselineWindow))
	return s.d.Store.AddRegionResult(ctx, target.tenantID, contracts.RegionResult{RegionID: region.ID, CheckID: target.checkID, At: now, KeepAfter: keep, ProbeResponse: response})
}

func (s *OperationsService) regions(ctx context.Context, tenantID string) (contracts.RegionReport, error) {
	now := time.Now().UTC()
	report := contracts.RegionReport{AsOf: now, Regions: []contracts.RegionStatus{}}
	settings, err := s.OverviewSettings(ctx, tenantID)
	if err != nil {
		return report, err
	}
	report.DegradedPercent = *settings.RegionDegradedPercent
	samples, err := s.d.Store.RegionSamples(ctx, tenantID, now.Add(-contracts.RegionRecentWindow), now.Add(-contracts.RegionBaselineWindow))
	if err != nil {
		return report, err
	}
	for _, sample := range samples {
		report.Regions = append(report.Regions, rules.ClassifyRegion(sample, report.DegradedPercent, now))
	}
	return report, nil
}
