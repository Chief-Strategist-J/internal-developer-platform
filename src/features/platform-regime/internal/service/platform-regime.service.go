/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM REGIME SERVICE

1. Service Orchestrator:
  - Registers and supersedes regime policies per tenant.
  - Falls back to declarative config baseline if no dynamic record exists for the tenant.
  - Enforces W3C distributed tracing spans on all queries.
  - Zero comments inside method bodies.
*/
package service

import (
	"context"
	stderrors "errors"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/platform-regime/internal/contracts"
	"internal-developer-platform/src/features/platform-regime/internal/domain/rules"
	"internal-developer-platform/src/features/platform-regime/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const regimeDeadlineMargin = 50 * time.Millisecond

type PlatformRegimeService struct {
	repo            ports.PlatformRegimeRepositoryPort
	defaultBaseline contracts.PlatformRegimePolicyRecord
	now             func() time.Time
}

func NewPlatformRegimeService(repo ports.PlatformRegimeRepositoryPort, baseline contracts.PlatformRegimePolicyRecord) *PlatformRegimeService {
	return &PlatformRegimeService{
		repo:            repo,
		defaultBaseline: baseline,
	}
}

func (s *PlatformRegimeService) WithClock(now func() time.Time) *PlatformRegimeService {
	s.now = now
	return s
}

func (s *PlatformRegimeService) currentTime() time.Time {
	if s.now != nil {
		return s.now().UTC()
	}
	return time.Time{}
}

func (s *PlatformRegimeService) RegisterRegimePolicy(ctx context.Context, cmd contracts.CreateRegimePolicyCommand) (*contracts.PlatformRegimePolicyRecord, error) {
	return instrument.SpanResult(ctx, "platform_regime.register", func(ctx context.Context) (*contracts.PlatformRegimePolicyRecord, error) {
		if err := s.ensureServiceReady(ctx); err != nil {
			return nil, err
		}
		if err := contracts.ValidateCreateRegimePolicyCommand(cmd); err != nil {
			return nil, instrument.Originate("validation", err)
		}
		record := buildRegimePolicyRecord(cmd, s.currentTime())
		if err := s.repo.Save(ctx, record); err != nil {
			return nil, err
		}
		return &record, nil
	}, attribute.String("tenant.id", cmd.TenantID), attribute.String("jurisdiction", cmd.Jurisdiction))
}

func (s *PlatformRegimeService) GetActiveRegimePolicy(ctx context.Context, tenantID string) (*contracts.PlatformRegimePolicyRecord, error) {
	return instrument.SpanResult(ctx, "platform_regime.get_active", func(ctx context.Context) (*contracts.PlatformRegimePolicyRecord, error) {
		if err := s.ensureServiceReady(ctx); err != nil {
			return nil, err
		}
		if tenantID == "" {
			return nil, instrument.Originate("validation", errors.NewValidationError("tenantId must not be empty"))
		}
		record, err := s.repo.GetActive(ctx, tenantID)
		if err == nil && record != nil {
			return record, nil
		}
		if err != nil && !errors.IsNotFoundError(err) {
			return nil, err
		}
		recordBaselineFallback(ctx, err)
		fallback := s.defaultBaseline
		fallback.TenantID = tenantID
		return &fallback, nil
	}, attribute.String("tenant.id", tenantID))
}

func (s *PlatformRegimeService) EvaluateWorkloadCompliance(ctx context.Context, tenantID string, input contracts.WorkloadComplianceInput) (bool, []contracts.ComplianceViolation, error) {
	type complianceEval struct {
		ok         bool
		violations []contracts.ComplianceViolation
	}
	res, err := instrument.SpanResult(ctx, "platform_regime.evaluate_compliance", func(ctx context.Context) (complianceEval, error) {
		if err := s.ensureServiceReady(ctx); err != nil {
			return complianceEval{}, err
		}
		regime, err := s.GetActiveRegimePolicy(ctx, tenantID)
		if err != nil {
			return complianceEval{}, err
		}
		if regime == nil {
			return complianceEval{}, instrument.Originate("internal", errors.NewInternalError("active platform regime policy unavailable"))
		}
		ok, violations := evaluateRegimeRules(ctx, input, *regime)
		instrument.SetAttrs(ctx, attribute.Bool("regime.compliant", ok), attribute.Int("regime.violations", len(violations)))
		return complianceEval{ok: ok, violations: violations}, nil
	}, attribute.String("tenant.id", tenantID), attribute.String("namespace", input.Namespace))
	if err != nil {
		return false, nil, err
	}
	return res.ok, res.violations, nil
}

func recordBaselineFallback(ctx context.Context, err error) {
	var origin interface{ OriginSpanID() string }
	if stderrors.As(err, &origin) {
		instrument.AddEvent(ctx, "error.recovered",
			attribute.String("app.error.origin_span_id", origin.OriginSpanID()),
			attribute.String("recovery.kind", "baseline_fallback"))
	}
}

func evaluateRegimeRules(ctx context.Context, input contracts.WorkloadComplianceInput, regime contracts.PlatformRegimePolicyRecord) (bool, []contracts.ComplianceViolation) {
	var ok bool
	var violations []contracts.ComplianceViolation
	instrument.Step(ctx, "platform_regime.rules.validate_workload", func(ctx context.Context) string {
		ok, violations = rules.ValidateWorkloadAgainstRegime(input, regime)
		ids := make([]string, 0, len(violations))
		for _, v := range violations {
			ids = append(ids, v.Rule)
		}
		instrument.AddEvent(ctx, "rule.decision", attribute.String("rule.table", "workload_regime"), attribute.Bool("decision", ok), attribute.StringSlice("rule.id", ids))
		return ""
	})
	return ok, violations
}

func (s *PlatformRegimeService) ensureServiceReady(ctx context.Context) error {
	if s == nil || s.repo == nil {
		return instrument.Originate("unavailable", errors.NewDownstreamUnavailableError("platform regime repository unavailable: fail-closed"))
	}
	return instrument.Originate("unavailable", resilience.ValidateDeadlineBudget(ctx, regimeDeadlineMargin, 0))
}

func buildRegimePolicyRecord(cmd contracts.CreateRegimePolicyCommand, now time.Time) contracts.PlatformRegimePolicyRecord {
	rawID := uuid.New().String()
	return contracts.PlatformRegimePolicyRecord{
		ID:                   rawID,
		PublicID:             contracts.ComputeRegimePolicyPublicID(rawID),
		TenantID:             cmd.TenantID,
		Source:               coalesceString(cmd.Source, "api"),
		ExternalID:           cmd.ExternalID,
		CorrelationID:        coalesceString(cmd.CorrelationID, uuid.New().String()),
		Jurisdiction:         cmd.Jurisdiction,
		AuditRetentionDays:   cmd.AuditRetentionDays,
		DataResidencyRegions: cmd.DataResidencyRegions,
		KMSKeyCustodyMode:    cmd.KMSKeyCustodyMode,
		RTOMinutesTier0:      cmd.RTOMinutesTier0,
		RPOMinutesTier0:      cmd.RPOMinutesTier0,
		RTOMinutesTier1:      cmd.RTOMinutesTier1,
		RPOMinutesTier1:      cmd.RPOMinutesTier1,
		ClusterMode:          cmd.ClusterMode,
		PrimaryRegionCount:   cmd.PrimaryRegionCount,
		StandbyRegionCount:   cmd.StandbyRegionCount,
		TenantIsolationMode:  cmd.TenantIsolationMode,
		Status:               contracts.RegimeStatusActive,
		Version:              1,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
}

func coalesceString(val string, fallback string) string {
	if val != "" {
		return val
	}
	return fallback
}
