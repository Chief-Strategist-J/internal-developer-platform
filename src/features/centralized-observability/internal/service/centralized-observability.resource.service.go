/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY RESOURCE SERVICE (V.3 role 06, Invariant B)

 1. Role:
    - Stores, pages and removes a tenant's log sources and health checks and runs due work.
 2. Invariants:
    - Writes are audited first; a change needs the current version. Zero inline comments below this header.
*/
package service

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type OperationsDeps struct {
	Store      ports.OperationsStore
	Monitor    *MonitoringService
	Audit      ports.ConnectionAuditor
	Servers    ports.ServerDirectory
	Changes    ports.ChangeHistory
	Planner    ports.RetentionPlanner
	AppChecks  ports.ApplicationCheckSource
	Thresholds ports.LatencyThresholdSource
	Secrets    ports.ConnectionSecretStore
	Regions    ports.RegionProber
	Settings   contracts.OperationsSettings
}

type OperationsService struct {
	d          OperationsDeps
	backfilled atomic.Bool
}

func NewOperationsService(d OperationsDeps) *OperationsService {
	return &OperationsService{d: d}
}

func (s *OperationsService) Settings() contracts.OperationsSettings { return s.d.Settings }

type Actor struct{ TenantID, ActorID string }

type document struct {
	body, status any
	runAt        *time.Time
}

func entry(who Actor, verb, targetType, id string) contracts.AuditEntry {
	return contracts.AuditEntry{ActorID: who.ActorID, Verb: verb, TargetType: targetType, TargetID: id}
}

func (s *OperationsService) audit(ctx context.Context, who Actor, verb, targetType, id string) error {
	if err := s.d.Audit.Record(ctx, who.TenantID, who.ActorID, verb, targetType, id); err != nil {
		return sharedErrors.NewDownstreamUnavailableError(contracts.MsgConnectionAudit)
	}
	return nil
}

func (s *OperationsService) List(ctx context.Context, tenantID string, q contracts.ResourceQuery) ([]contracts.Resource, error) {
	return s.d.Store.List(ctx, tenantID, q)
}

func (s *OperationsService) Get(ctx context.Context, tenantID, kind, id string) (contracts.Resource, error) {
	return s.d.Store.Get(ctx, tenantID, kind, id)
}

func (s *OperationsService) all(ctx context.Context, tenantID, kind string) ([]contracts.Resource, error) {
	out, after := []contracts.Resource{}, ""
	for {
		page, err := s.d.Store.List(ctx, tenantID, contracts.ResourceQuery{Kind: kind, AfterID: after, Limit: s.d.Settings.WorkerBatch})
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if len(page) < s.d.Settings.WorkerBatch {
			return out, nil
		}
		after = page[len(page)-1].ID
	}
}

func (s *OperationsService) create(ctx context.Context, who Actor, kind string, doc document) (contracts.Resource, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return contracts.Resource{}, err
	}
	res := contracts.Resource{ID: id.String(), TenantID: who.TenantID, Kind: kind, Version: 1}
	if res.Body, err = json.Marshal(doc.body); err != nil {
		return res, err
	}
	if res.Status, err = json.Marshal(doc.status); err != nil {
		return res, err
	}
	if err = s.audit(ctx, who, kind+"_create_requested", kind, res.ID); err != nil {
		return res, err
	}
	if err = s.d.Store.Insert(ctx, res, doc.runAt); err != nil {
		return res, err
	}
	return s.d.Store.Get(ctx, who.TenantID, kind, res.ID)
}

func (s *OperationsService) replace(ctx context.Context, actorID string, res contracts.Resource, body any, expected int64) (contracts.Resource, error) {
	var err error
	if res.Body, err = json.Marshal(body); err != nil {
		return res, err
	}
	if err = s.audit(ctx, Actor{res.TenantID, actorID}, res.Kind+"_update_requested", res.Kind, res.ID); err != nil {
		return res, err
	}
	if err = s.d.Store.Update(ctx, res, expected); err != nil {
		return res, err
	}
	return s.d.Store.Get(ctx, res.TenantID, res.Kind, res.ID)
}

func (s *OperationsService) CreateLogSource(ctx context.Context, tenantID, actorID string, spec contracts.LogSourceSpec) (contracts.Resource, error) {
	if err := rules.CheckLogSource(spec); err != nil {
		return contracts.Resource{}, err
	}
	return s.create(ctx, Actor{tenantID, actorID}, contracts.KindLogSource, document{spec, map[string]any{}, nil})
}

func set[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

func (s *OperationsService) PatchLogSource(ctx context.Context, who Actor, id string, expected int64, p contracts.LogSourcePatch) (contracts.Resource, error) {
	res, err := s.d.Store.Get(ctx, who.TenantID, contracts.KindLogSource, id)
	if err != nil {
		return res, err
	}
	var spec contracts.LogSourceSpec
	if err = json.Unmarshal(res.Body, &spec); err != nil {
		return res, err
	}
	set(&spec.Name, p.Name)
	set(&spec.Path, p.Path)
	set(&spec.Selector, p.Selector)
	set(&spec.Enabled, p.Enabled)
	if err = rules.CheckLogSource(spec); err != nil {
		return res, err
	}
	return s.replace(ctx, who.ActorID, res, spec, expected)
}

func (s *OperationsService) Delete(ctx context.Context, who Actor, kind, id string, expected int64) error {
	if _, err := s.d.Store.Get(ctx, who.TenantID, kind, id); err != nil {
		return err
	}
	if err := s.audit(ctx, who, kind+"_delete_requested", kind, id); err != nil {
		return err
	}
	return s.d.Store.Delete(ctx, who.TenantID, kind, id, expected)
}

func (s *OperationsService) CreateCheck(ctx context.Context, tenantID, actorID string, spec contracts.HealthCheckSpec) (contracts.Resource, error) {
	spec.ExternalID = ""
	if spec.PeriodSeconds == 0 {
		spec.PeriodSeconds = contracts.DefaultPeriodSeconds
	}
	if spec.TimeoutSeconds == 0 {
		spec.TimeoutSeconds = contracts.DefaultTimeoutSeconds
	}
	if spec.FailureThreshold == 0 {
		spec.FailureThreshold = contracts.DefaultFailureThreshold
	}
	if spec.SuccessThreshold == 0 {
		spec.SuccessThreshold = contracts.DefaultSuccessThreshold
	}
	if err := rules.CheckHealthCheck(spec); err != nil {
		return contracts.Resource{}, err
	}
	now := time.Now().UTC()
	return s.create(ctx, Actor{tenantID, actorID}, contracts.KindHealthCheck, document{spec, contracts.CheckStatus{State: contracts.StateUnknown}, &now})
}

func (s *OperationsService) PatchCheck(ctx context.Context, who Actor, id string, expected int64, p contracts.HealthCheckPatch) (contracts.Resource, error) {
	res, err := s.d.Store.Get(ctx, who.TenantID, contracts.KindHealthCheck, id)
	if err != nil {
		return res, err
	}
	var spec contracts.HealthCheckSpec
	if err = json.Unmarshal(res.Body, &spec); err != nil {
		return res, err
	}
	if spec.ExternalID != "" {
		return res, sharedErrors.NewRuleViolationError(contracts.RuleCheckManagedElsewhere, contracts.MsgCheckManagedElsewhere)
	}
	set(&spec.Name, p.Name)
	set(&spec.Target, p.Target)
	set(&spec.Module, p.Module)
	set(&spec.PeriodSeconds, p.PeriodSeconds)
	set(&spec.TimeoutSeconds, p.TimeoutSeconds)
	set(&spec.FailureThreshold, p.FailureThreshold)
	set(&spec.SuccessThreshold, p.SuccessThreshold)
	set(&spec.DegradedLatencyMs, p.DegradedLatencyMs)
	if err = rules.CheckHealthCheck(spec); err != nil {
		return res, err
	}
	return s.replace(ctx, who.ActorID, res, spec, expected)
}

func (s *OperationsService) CheckResults(ctx context.Context, tenantID, checkID, beforeID string, limit int) ([]contracts.CheckResult, error) {
	if _, err := s.d.Store.Get(ctx, tenantID, contracts.KindHealthCheck, checkID); err != nil {
		return nil, err
	}
	return s.d.Store.Results(ctx, tenantID, checkID, beforeID, limit)
}
