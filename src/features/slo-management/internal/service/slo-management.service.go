/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT DOMAIN ORCHESTRATOR (V.3 role 06, DM-34, DM-42, OB-03..80)

 1. Commands & Queries:
    - COMMAND CreateSLODefinition, TransitionSLOLifecycle, EvaluateSLO, CreateOverride, RevokeOverride,
    CheckBudgetGate (read-only or atomic :enforce), GenerateMonthlyScorecard.
    - QUERY GetSLODefinition, ListSLODefinitions, ExportSLOCRD, ListMonthlyScorecards.
 2. Invariants:
    - Zero DB transactions held during Prometheus/Notifier HTTP calls (DM-42).
    - Zero time.Now() or rand; uses ClockPort & IDGeneratorPort.
    - ExpectedVersion enforced on lifecycle & override mutations (DM-34 -> 412).
    - Zero inline comments below package; <= 30 non-blank lines and <= 5 params per function.
*/
package service

import (
	"context"
	stderrors "errors"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/domain/machines"
	"internal-developer-platform/src/features/slo-management/internal/domain/rules"
	"internal-developer-platform/src/features/slo-management/internal/domain/workflows"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type ServiceDeps struct {
	Repo         ports.SLORepositoryPort
	PromQL       ports.PrometheusQueryPort
	Notifier     ports.IncidentNotifierPort
	CRDExporter  ports.SLOCRDExporterPort
	Clock        ports.ClockPort
	IDGen        ports.IDGeneratorPort
	PolicyConfig contracts.SLOPolicyConfig
}

type TransitionSLOLifecycleInput struct {
	TenantID        string
	SLOID           string
	Event           machines.SLOLifecycleEvent
	ExpectedVersion int64
}

type EvaluateSLOInput struct {
	TenantID     string
	SLOID        string
	WindowBucket string
}

type RevokeOverrideInput struct {
	TenantID        string
	OverrideID      string
	Reason          string
	ExpectedVersion int64
}

type SLOManagementService struct {
	deps ServiceDeps
}

func NewSLOManagementService(deps ServiceDeps) (*SLOManagementService, error) {
	if err := validateServiceDeps(deps); err != nil {
		return nil, err
	}
	return &SLOManagementService{deps: deps}, nil
}

func validateServiceDeps(deps ServiceDeps) error {
	if deps.Repo == nil || deps.PromQL == nil || deps.Notifier == nil || deps.CRDExporter == nil {
		return instrument.NewError("ConfigError", "repository, prometheus, notifier, and CRD exporter ports are required")
	}
	if deps.Clock == nil || deps.IDGen == nil {
		return instrument.NewError("ConfigError", "clock and ID generator ports are required")
	}
	return instrument.FromExternal(deps.PolicyConfig.Validate())
}

func (s *SLOManagementService) UpsertTenantRef(ctx context.Context, tenantID string, status string) error {
	return instrument.SpanWithDepth(ctx, "slo_management.service.upsert_tenant_ref", instrument.D1, func(c context.Context) error {
		return mapPortErr(s.deps.Repo.UpsertTenantRef(c, tenantID, status, s.deps.Clock.NowUTC()))
	}, attribute.String("tenant.id", tenantID))
}

func (s *SLOManagementService) CreateSLODefinition(ctx context.Context, slo contracts.SLODefinition) (*contracts.SLODefinition, error) {
	return instrument.SpanResultWithDepth(ctx, "slo_management.service.create_slo", instrument.D1, func(c context.Context) (*contracts.SLODefinition, error) {
		if err := s.validateSLOInRole(c, slo); err != nil {
			return nil, err
		}
		now := s.deps.Clock.NowUTC()
		slo.ID, slo.PublicID = s.deps.IDGen.NewUUID(), s.deps.IDGen.NewPublicID("slo")
		slo.Status, slo.Version, slo.CreatedAt, slo.UpdatedAt = contracts.SLOStatusDraft, 1, now, now
		evt, err := s.buildLifecycleOutbox(slo, now)
		if err != nil {
			return nil, err
		}
		if err := s.deps.Repo.CreateSLODefinitionWithOutbox(c, slo, evt); err != nil {
			return nil, mapPortErr(err)
		}
		return &slo, nil
	}, attribute.String("tenant.id", slo.TenantID), attribute.String("service.name", slo.ServiceName))
}

func (s *SLOManagementService) validateSLOInRole(ctx context.Context, slo contracts.SLODefinition) error {
	return instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "slo-management", Role: "rules", Op: "validate_slo_spec", MinDepth: instrument.D1,
	}, func(c context.Context) error {
		err := rules.ValidateSLODefinition(slo, s.deps.PolicyConfig)
		addValidationResult(c, err)
		return instrument.FromExternal(err)
	})
}

func (s *SLOManagementService) TransitionSLOLifecycle(ctx context.Context, in TransitionSLOLifecycleInput) (*contracts.SLODefinition, error) {
	return instrument.SpanResultWithDepth(ctx, "slo_management.service.transition_lifecycle", instrument.D1, func(c context.Context) (*contracts.SLODefinition, error) {
		slo, err := s.deps.Repo.GetSLODefinitionByID(c, in.TenantID, in.SLOID)
		if err != nil {
			return nil, mapPortErr(err)
		}
		if err := checkExpectedVersion(slo.Version, in.ExpectedVersion); err != nil {
			return nil, err
		}
		next, err := s.transitionSLOInRole(c, slo.Status, in.Event)
		if err != nil {
			return nil, err
		}
		return s.commitSLOLifecycle(c, *slo, next)
	}, attribute.String("tenant.id", in.TenantID), attribute.String("slo.id", in.SLOID))
}

func (s *SLOManagementService) commitSLOLifecycle(ctx context.Context, slo contracts.SLODefinition, next contracts.SLOStatus) (*contracts.SLODefinition, error) {
	expected := slo.Version
	now := s.deps.Clock.NowUTC()
	slo.Status, slo.Version, slo.UpdatedAt = next, expected+1, now
	evt, err := s.buildLifecycleOutbox(slo, now)
	if err != nil {
		return nil, err
	}
	if err := s.deps.Repo.UpdateSLOLifecycleWithOutbox(ctx, slo, expected, evt); err != nil {
		return nil, mapPortErr(err)
	}
	return &slo, nil
}

func (s *SLOManagementService) EvaluateSLO(ctx context.Context, in EvaluateSLOInput) (*contracts.SLOEvaluation, error) {
	return instrument.SpanResultWithDepth(ctx, "slo_management.service.evaluate_slo", instrument.D1, func(c context.Context) (*contracts.SLOEvaluation, error) {
		if !validWindowBucket(in.WindowBucket) {
			return nil, instrument.FromExternal(contracts.NewDomainError(contracts.DomainErrValidation, "SLO-EVAL-BUCKET", "windowBucket must be a UTC minute (20060102T1504) or an RFC 3339 time"))
		}
		slo, err := s.deps.Repo.GetSLODefinitionByID(c, in.TenantID, in.SLOID)
		if err != nil {
			return nil, mapPortErr(err)
		}
		if slo.Status != contracts.SLOStatusActive && slo.Status != contracts.SLOStatusFrozen {
			return nil, instrument.FromExternal(contracts.NewDomainError(contracts.DomainErrConflict, "SLO-EVAL-STATE", "only ACTIVE or FROZEN SLOs can be evaluated"))
		}
		return s.executeEvaluationLoop(c, *slo, in.WindowBucket)
	}, attribute.String("tenant.id", in.TenantID), attribute.String("slo.id", in.SLOID))
}

const windowBucketLayout = "20060102T1504"

func validWindowBucket(bucket string) bool {
	_, compactErr := time.Parse(windowBucketLayout, bucket)
	_, rfcErr := time.Parse(time.RFC3339, bucket)
	return bucket == "" || compactErr == nil || rfcErr == nil
}

func (s *SLOManagementService) executeEvaluationLoop(ctx context.Context, slo contracts.SLODefinition, bucket string) (*contracts.SLOEvaluation, error) {
	now := s.deps.Clock.NowUTC()
	if bucket == "" {
		bucket = now.Format(windowBucketLayout)
	}
	sample, err := s.deps.PromQL.QuerySLIMetrics(ctx, ports.PromQLSampleInput{
		TenantID: slo.TenantID, SLO: slo, Config: s.deps.PolicyConfig, Now: now,
	})
	if err != nil {
		return nil, mapPortErr(err)
	}
	plan, err := s.planEvaluationInRole(ctx, slo, sample, bucket, now)
	if err != nil {
		return nil, err
	}
	return s.persistAndDispatchEvaluation(ctx, slo, plan, now)
}

func (s *SLOManagementService) planEvaluationInRole(
	ctx context.Context,
	slo contracts.SLODefinition,
	sample contracts.SLIMetricSample,
	bucket string,
	now time.Time,
) (workflows.EvaluationPlan, error) {
	var plan workflows.EvaluationPlan
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "slo-management", Role: "workflow", Op: "plan_evaluation", MinDepth: instrument.D1,
	}, func(c context.Context) error {
		var pErr error
		plan, pErr = workflows.BuildEvaluationPlan(workflows.EvaluationPlanInput{
			SLO: slo, Sample: sample, WindowBucket: bucket, PolicyConfig: s.deps.PolicyConfig, Now: now,
		})
		addWorkflowStep(c, "plan_evaluation", pErr)
		instrument.AddEvent(c, "rule.decision",
			attribute.String("rule.table", "burn_rate"),
			attribute.String("decision", string(plan.BurnDecision.Classification)),
			attribute.Bool("dispatch", plan.BurnDecision.ShouldDispatch),
			attribute.Bool("freeze", plan.ShouldFreeze),
			attribute.Bool("recover_freeze", plan.ShouldRecoverFreeze))
		return instrument.FromExternal(pErr)
	})
	return plan, err
}

func (s *SLOManagementService) persistAndDispatchEvaluation(
	ctx context.Context,
	slo contracts.SLODefinition,
	plan workflows.EvaluationPlan,
	now time.Time,
) (*contracts.SLOEvaluation, error) {
	plan.Evaluation.ID, plan.Evaluation.PublicID = s.deps.IDGen.NewUUID(), s.deps.IDGen.NewPublicID("eval")
	persistIn, err := s.buildPersistEvalInput(ctx, slo, plan, now)
	if err != nil {
		return nil, err
	}
	if err := s.deps.Repo.PersistEvaluationWithFreezeAndOutbox(ctx, persistIn); err != nil {
		return nil, mapPortErr(err)
	}
	if plan.BurnDecision.ShouldDispatch {
		if dErr := s.dispatchBurnAlert(ctx, slo, plan, now); dErr != nil {
			return nil, dErr
		}
	}
	return &plan.Evaluation, nil
}

func (s *SLOManagementService) buildPersistEvalInput(
	ctx context.Context,
	slo contracts.SLODefinition,
	plan workflows.EvaluationPlan,
	now time.Time,
) (ports.PersistEvaluationInput, error) {
	updatedSLO := slo
	updatedSLO.Status, updatedSLO.UpdatedAt = plan.NextSLOStatus, now
	outbox, err := s.buildEvalOutboxEvents(slo, plan, now)
	if err != nil {
		return ports.PersistEvaluationInput{}, err
	}
	out := ports.PersistEvaluationInput{
		SLO: updatedSLO, SLOChanged: plan.SLOStatusChanged, ExpectedSLOVer: slo.Version,
		Evaluation: plan.Evaluation, OutboxEvents: outbox,
	}
	return s.attachFreezeMutation(ctx, slo, plan, out, now)
}

func (s *SLOManagementService) attachFreezeMutation(
	ctx context.Context,
	slo contracts.SLODefinition,
	plan workflows.EvaluationPlan,
	in ports.PersistEvaluationInput,
	now time.Time,
) (ports.PersistEvaluationInput, error) {
	if plan.ShouldFreeze {
		in.Freeze = &contracts.ErrorBudgetFreeze{
			ID: s.deps.IDGen.NewUUID(), PublicID: s.deps.IDGen.NewPublicID("frz"),
			TenantID: slo.TenantID, SLOID: slo.ID, ServiceName: slo.ServiceName,
			FreezeMode: slo.FreezeMode, RemainingBudgetPpm: plan.Evaluation.RemainingBudgetPpm,
			Status: contracts.FreezeStatusActive, Reason: "error budget exhausted",
			ActivatedAt: now, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
	}
	if plan.ShouldRecoverFreeze {
		activeFrz, err := s.deps.Repo.GetActiveFreezeBySLO(ctx, slo.TenantID, slo.ID)
		if err != nil {
			return ports.PersistEvaluationInput{}, mapPortErr(err)
		}
		if activeFrz != nil {
			in.RecoverFreezeID, in.RecoverFreezeVer = activeFrz.ID, activeFrz.Version
		}
	}
	return in, nil
}

func (s *SLOManagementService) dispatchBurnAlert(
	ctx context.Context,
	slo contracts.SLODefinition,
	plan workflows.EvaluationPlan,
	now time.Time,
) error {
	intent, err := s.deps.Repo.CreateAlertDispatchIntent(ctx, contracts.AlertDispatch{
		ID: s.deps.IDGen.NewUUID(), PublicID: s.deps.IDGen.NewPublicID("dsp"),
		TenantID: slo.TenantID, SLOID: slo.ID, EvaluationID: plan.Evaluation.ID,
		IdempotencyKey: plan.DispatchIdempKey, Channel: plan.BurnDecision.Channel,
		Severity: plan.BurnDecision.Classification, BurnRateMilli: plan.BurnDecision.BurnRateMilli,
		SLAMinutes: plan.BurnDecision.SLAMinutes, Status: contracts.DispatchStatusPending,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return mapPortErr(err)
	}
	if intent.Status == contracts.DispatchStatusDispatched || intent.Status == contracts.DispatchStatusResolved {
		return nil
	}
	return s.executeAndRecordDispatch(ctx, slo, *intent)
}

func (s *SLOManagementService) executeAndRecordDispatch(ctx context.Context, slo contracts.SLODefinition, intent contracts.AlertDispatch) error {
	summary := fmt.Sprintf("[%s] Service %s SLO %s burn rate %d milli", intent.Severity, slo.ServiceName, slo.Name, intent.BurnRateMilli)
	res, dispErr := s.deps.Notifier.DispatchAlert(ctx, ports.DispatchAlertInput{
		TenantID: slo.TenantID, SLO: slo, Dispatch: intent, Summary: summary, IdempotencyKey: intent.IdempotencyKey,
	})
	now := s.deps.Clock.NowUTC()
	expectedVer := intent.Version
	intent.Status, intent.ExternalRef, intent.LastError, intent.UpdatedAt = resolveDispatchOutcome(res, dispErr), res.ExternalRef, res.ErrorDetail, now
	intent.Version = expectedVer + 1
	evt, evtErr := s.buildDispatchOutbox(intent, now)
	if evtErr != nil {
		return evtErr
	}
	if uErr := s.deps.Repo.UpdateAlertDispatchWithOutbox(ctx, intent, expectedVer, &evt); uErr != nil {
		return mapPortErr(uErr)
	}
	if dispErr != nil {
		return mapPortErr(dispErr)
	}
	return nil
}

func resolveDispatchOutcome(res ports.DispatchAlertResult, err error) contracts.DispatchStatus {
	if res.Status != "" {
		return res.Status
	}
	if err != nil {
		return contracts.DispatchStatusPendingConfirmation
	}
	return contracts.DispatchStatusDispatched
}

func (s *SLOManagementService) CreateOverride(ctx context.Context, cmd contracts.CreateOverrideCommand) (*contracts.IssuedOverrideResult, error) {
	return instrument.SpanResultWithDepth(ctx, "slo_management.service.create_override", instrument.D1, func(c context.Context) (*contracts.IssuedOverrideResult, error) {
		slo, freeze, err := s.loadSLOAndFreeze(c, cmd.TenantID, cmd.SLOID)
		if err != nil {
			return nil, err
		}
		approverRole, err := s.validateOverrideInRole(c, *slo, cmd, freeze != nil)
		if err != nil {
			return nil, err
		}
		return s.persistNewOverride(c, *slo, cmd, approverRole)
	}, attribute.String("tenant.id", cmd.TenantID), attribute.String("slo.id", cmd.SLOID))
}

func (s *SLOManagementService) loadSLOAndFreeze(ctx context.Context, tenantID string, sloID string) (*contracts.SLODefinition, *contracts.ErrorBudgetFreeze, error) {
	slo, err := s.deps.Repo.GetSLODefinitionByID(ctx, tenantID, sloID)
	if err != nil {
		return nil, nil, mapPortErr(err)
	}
	freeze, err := s.deps.Repo.GetActiveFreezeBySLO(ctx, tenantID, slo.ID)
	if err != nil {
		return nil, nil, mapPortErr(err)
	}
	return slo, freeze, nil
}

func (s *SLOManagementService) validateOverrideInRole(
	ctx context.Context,
	slo contracts.SLODefinition,
	cmd contracts.CreateOverrideCommand,
	freezeActive bool,
) (string, error) {
	var role string
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "slo-management", Role: "rules", Op: "validate_override", MinDepth: instrument.D1,
	}, func(c context.Context) error {
		var rErr error
		role, rErr = rules.ValidateCreateOverride(slo, cmd, freezeActive, s.deps.PolicyConfig)
		addValidationResult(c, rErr)
		return instrument.FromExternal(rErr)
	})
	return role, err
}

func (s *SLOManagementService) persistNewOverride(
	ctx context.Context,
	slo contracts.SLODefinition,
	cmd contracts.CreateOverrideCommand,
	approverRole string,
) (*contracts.IssuedOverrideResult, error) {
	now := s.deps.Clock.NowUTC()
	rawToken := s.deps.IDGen.NewOpaqueToken()
	ov := contracts.BudgetOverride{
		ID: s.deps.IDGen.NewUUID(), PublicID: s.deps.IDGen.NewPublicID("ovr"),
		TenantID: slo.TenantID, SLOID: slo.ID, ServiceName: slo.ServiceName,
		OverrideTokenHash: rules.HashOverrideToken(rawToken), ApprovedBy: cmd.ApprovedBy,
		ApproverRole: approverRole, Justification: cmd.Justification,
		ExpiresAt: now.Add(time.Duration(cmd.TTLSeconds) * time.Second),
		Status:    contracts.OverrideStatusActive, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	instrument.Snapshot(ctx, "override.created",
		instrument.SnapshotField{Key: "approved.by", Value: cmd.ApprovedBy, Class: instrument.DataClassPersonal},
		instrument.SnapshotField{Key: "override.token", Value: rawToken, Class: instrument.DataClassSecret},
	)
	evt, err := s.buildOverrideCreatedOutbox(ov, now)
	if err != nil {
		return nil, err
	}
	if err := s.deps.Repo.CreateOverrideWithOutbox(ctx, ov, evt); err != nil {
		return nil, mapPortErr(err)
	}
	return &contracts.IssuedOverrideResult{Override: ov, RawToken: rawToken}, nil
}

func (s *SLOManagementService) RevokeOverride(ctx context.Context, in RevokeOverrideInput) (*contracts.BudgetOverride, error) {
	return instrument.SpanResultWithDepth(ctx, "slo_management.service.revoke_override", instrument.D1, func(c context.Context) (*contracts.BudgetOverride, error) {
		ov, err := s.deps.Repo.GetOverrideByID(c, in.TenantID, in.OverrideID)
		if err != nil {
			return nil, mapPortErr(err)
		}
		if err := checkExpectedVersion(ov.Version, in.ExpectedVersion); err != nil {
			return nil, err
		}
		next, err := s.transitionOverrideInRole(c, ov.Status, machines.EventRevokeOverride)
		if err != nil {
			return nil, err
		}
		return s.commitOverrideRevoke(c, *ov, next)
	}, attribute.String("tenant.id", in.TenantID), attribute.String("override.id", in.OverrideID))
}

func (s *SLOManagementService) commitOverrideRevoke(ctx context.Context, ov contracts.BudgetOverride, next contracts.OverrideStatus) (*contracts.BudgetOverride, error) {
	expected, now := ov.Version, s.deps.Clock.NowUTC()
	ov.Status, ov.Version, ov.UpdatedAt = next, expected+1, now
	evt, err := s.buildOverrideConsumedOutbox(ov, now)
	if err != nil {
		return nil, err
	}
	if err := s.deps.Repo.UpdateOverrideStatusWithOutbox(ctx, ov, expected, evt); err != nil {
		return nil, mapPortErr(err)
	}
	return &ov, nil
}

func (s *SLOManagementService) CheckBudgetGate(ctx context.Context, cmd contracts.BudgetGateCheckCommand) (contracts.BudgetGateDecision, error) {
	return instrument.SpanResultWithDepth(ctx, "slo_management.service.check_budget_gate", instrument.D1, func(c context.Context) (contracts.BudgetGateDecision, error) {
		slo, err := s.deps.Repo.GetSLODefinitionByService(c, cmd.TenantID, cmd.ServiceName)
		if err != nil {
			return contracts.BudgetGateDecision{}, mapPortErr(err)
		}
		return s.evaluateAndMaybeConsumeGate(c, *slo, cmd)
	}, attribute.String("tenant.id", cmd.TenantID), attribute.String("service.name", cmd.ServiceName))
}

func (s *SLOManagementService) evaluateAndMaybeConsumeGate(
	ctx context.Context,
	slo contracts.SLODefinition,
	cmd contracts.BudgetGateCheckCommand,
) (contracts.BudgetGateDecision, error) {
	remPpm, freezeActive, err := s.loadBudgetAndFreezeState(ctx, slo)
	if err != nil {
		return contracts.BudgetGateDecision{}, err
	}
	ov, err := s.lookupOverrideIfEnforcing(ctx, cmd)
	if err != nil {
		return contracts.BudgetGateDecision{}, err
	}
	now := s.deps.Clock.NowUTC()
	plan, err := s.planGateInRole(ctx, workflows.GatePlanInput{
		SLO: slo, RemainingBudgetPpm: remPpm, FreezeActive: freezeActive, Cmd: cmd, Override: ov, Now: now,
	})
	if err != nil {
		return plan.Decision, err
	}
	if plan.ConsumeOverride {
		return s.consumeGateOverride(ctx, plan, now)
	}
	return plan.Decision, nil
}

func (s *SLOManagementService) loadBudgetAndFreezeState(ctx context.Context, slo contracts.SLODefinition) (int64, bool, error) {
	freeze, err := s.deps.Repo.GetActiveFreezeBySLO(ctx, slo.TenantID, slo.ID)
	if err != nil {
		return 0, false, mapPortErr(err)
	}
	latestEval, evalErr := s.deps.Repo.GetLatestEvaluationBySLO(ctx, slo.TenantID, slo.ID)
	if evalErr != nil && !isPortNotFound(evalErr) {
		return 0, false, mapPortErr(evalErr)
	}
	addRecovered(ctx, evalErr, "default_budget")
	remPpm := contracts.PpmScale
	if latestEval != nil {
		remPpm = latestEval.RemainingBudgetPpm
	} else if freeze != nil {
		remPpm = freeze.RemainingBudgetPpm
	}
	return remPpm, freeze != nil, nil
}

func (s *SLOManagementService) lookupOverrideIfEnforcing(ctx context.Context, cmd contracts.BudgetGateCheckCommand) (*contracts.BudgetOverride, error) {
	if !cmd.Enforce || cmd.OverrideToken == "" {
		return nil, nil
	}
	ov, err := s.deps.Repo.GetOverrideByTokenHash(ctx, cmd.TenantID, rules.HashOverrideToken(cmd.OverrideToken))
	if err != nil {
		return nil, mapPortErr(err)
	}
	return ov, nil
}

func (s *SLOManagementService) planGateInRole(ctx context.Context, in workflows.GatePlanInput) (workflows.GatePlan, error) {
	var plan workflows.GatePlan
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "slo-management", Role: "workflow", Op: "plan_deployment_gate", MinDepth: instrument.D1,
	}, func(c context.Context) error {
		var pErr error
		plan, pErr = workflows.PlanDeploymentGate(in)
		addWorkflowStep(c, "plan_deployment_gate", pErr)
		instrument.AddEvent(c, "rule.decision",
			attribute.String("rule.table", "freeze_gate"),
			attribute.String("rule.id", plan.Decision.ReasonCode),
			attribute.Bool("decision", plan.Decision.Allowed),
			attribute.Bool("override.consumed", plan.ConsumeOverride))
		return instrument.FromExternal(pErr)
	})
	return plan, err
}

func (s *SLOManagementService) consumeGateOverride(ctx context.Context, plan workflows.GatePlan, now time.Time) (contracts.BudgetGateDecision, error) {
	expectedVer := plan.UpdatedOverride.Version
	plan.UpdatedOverride.Version = expectedVer + 1
	plan.UpdatedOverride.UpdatedAt = now
	evt, err := s.buildOverrideConsumedOutbox(plan.UpdatedOverride, now)
	if err != nil {
		return contracts.BudgetGateDecision{}, err
	}
	if err := s.deps.Repo.ConsumeOverrideWithOutbox(ctx, plan.UpdatedOverride, expectedVer, now, evt); err != nil {
		return contracts.BudgetGateDecision{}, mapPortErr(err)
	}
	instrument.Log(ctx, observability.LogLevelInfo, "consumed single-use freeze override", observability.String("slo_id", plan.Decision.SLOID))
	return plan.Decision, nil
}

func (s *SLOManagementService) GenerateMonthlyScorecard(ctx context.Context, tenantID string, periodMonth string) (*contracts.MonthlyScorecard, error) {
	return instrument.SpanResultWithDepth(ctx, "slo_management.service.generate_scorecard", instrument.D1, func(c context.Context) (*contracts.MonthlyScorecard, error) {
		slos, err := s.deps.Repo.ListSLODefinitions(c, contracts.SLOFilter{TenantID: tenantID, Limit: 200})
		if err != nil {
			return nil, mapPortErr(err)
		}
		items, err := s.collectScorecardItems(c, tenantID, slos)
		if err != nil {
			return nil, err
		}
		return s.persistMonthlyScorecard(c, tenantID, periodMonth, items)
	}, attribute.String("tenant.id", tenantID), attribute.String("period.month", periodMonth))
}

func (s *SLOManagementService) collectScorecardItems(ctx context.Context, tenantID string, slos []contracts.SLODefinition) ([]workflows.ServiceScorecardInput, error) {
	items := make([]workflows.ServiceScorecardInput, 0, len(slos))
	for _, slo := range slos {
		if slo.Status == contracts.SLOStatusRetired {
			continue
		}
		eval, err := s.deps.Repo.GetLatestEvaluationBySLO(ctx, tenantID, slo.ID)
		if err != nil && !isPortNotFound(err) {
			return nil, mapPortErr(err)
		}
		addRecovered(ctx, err, "default_budget")
		sliPpm, remPpm := contracts.PpmScale, contracts.PpmScale
		if eval != nil {
			sliPpm, remPpm = eval.SLIPpm, eval.RemainingBudgetPpm
		}
		items = append(items, workflows.ServiceScorecardInput{SLO: slo, AchievedSLIPpm: sliPpm, RemainingBudgetPpm: remPpm})
	}
	return items, nil
}

func (s *SLOManagementService) persistMonthlyScorecard(
	ctx context.Context,
	tenantID string,
	periodMonth string,
	items []workflows.ServiceScorecardInput,
) (*contracts.MonthlyScorecard, error) {
	now := s.deps.Clock.NowUTC()
	var sc contracts.MonthlyScorecard
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "slo-management", Role: "workflow", Op: "build_monthly_scorecard", MinDepth: instrument.D1,
	}, func(c context.Context) error {
		var pErr error
		sc, pErr = workflows.BuildMonthlyScorecardPlan(workflows.ScorecardPlanInput{
			TenantID: tenantID, PeriodMonth: periodMonth, Items: items, Now: now,
		})
		addWorkflowStep(c, "build_monthly_scorecard", pErr)
		return instrument.FromExternal(pErr)
	})
	if err != nil {
		return nil, err
	}
	sc.ID, sc.PublicID = s.deps.IDGen.NewUUID(), s.deps.IDGen.NewPublicID("sc")
	evt, eErr := s.buildScorecardOutbox(sc, now)
	if eErr != nil {
		return nil, eErr
	}
	if sErr := s.deps.Repo.SaveMonthlyScorecardWithOutbox(ctx, sc, evt); sErr != nil {
		return nil, mapPortErr(sErr)
	}
	return &sc, nil
}

func (s *SLOManagementService) ExportSLOCRD(ctx context.Context, tenantID string, sloID string) (ports.CRDExportResult, error) {
	return instrument.SpanResultWithDepth(ctx, "slo_management.service.export_crd", instrument.D1, func(c context.Context) (ports.CRDExportResult, error) {
		slo, err := s.deps.Repo.GetSLODefinitionByID(c, tenantID, sloID)
		if err != nil {
			return ports.CRDExportResult{}, mapPortErr(err)
		}
		res, cErr := s.deps.CRDExporter.ExportCRD(c, *slo, s.deps.PolicyConfig)
		if cErr != nil {
			return ports.CRDExportResult{}, mapPortErr(cErr)
		}
		return res, nil
	}, attribute.String("tenant.id", tenantID), attribute.String("slo.id", sloID))
}

func (s *SLOManagementService) GetSLODefinition(ctx context.Context, tenantID string, id string) (*contracts.SLODefinition, error) {
	return instrument.SpanResultWithDepth(ctx, "slo_management.service.get_slo", instrument.D1, func(c context.Context) (*contracts.SLODefinition, error) {
		slo, err := s.deps.Repo.GetSLODefinitionByID(c, tenantID, id)
		return slo, mapPortErr(err)
	}, attribute.String("tenant.id", tenantID), attribute.String("slo.id", id))
}

func (s *SLOManagementService) ListSLODefinitions(ctx context.Context, filter contracts.SLOFilter) ([]contracts.SLODefinition, error) {
	return instrument.SpanResultWithDepth(ctx, "slo_management.service.list_slos", instrument.D1, func(c context.Context) ([]contracts.SLODefinition, error) {
		items, err := s.deps.Repo.ListSLODefinitions(c, filter)
		return items, mapPortErr(err)
	}, attribute.String("tenant.id", filter.TenantID))
}

func (s *SLOManagementService) ListMonthlyScorecards(ctx context.Context, filter contracts.ScorecardFilter) ([]contracts.MonthlyScorecard, error) {
	return instrument.SpanResultWithDepth(ctx, "slo_management.service.list_scorecards", instrument.D1, func(c context.Context) ([]contracts.MonthlyScorecard, error) {
		items, err := s.deps.Repo.ListMonthlyScorecards(c, filter)
		return items, mapPortErr(err)
	}, attribute.String("tenant.id", filter.TenantID))
}

func (s *SLOManagementService) transitionSLOInRole(ctx context.Context, current contracts.SLOStatus, event machines.SLOLifecycleEvent) (contracts.SLOStatus, error) {
	var next contracts.SLOStatus
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "slo-management", Role: "machine", Op: "slo_lifecycle", MinDepth: instrument.D1,
	}, func(c context.Context) error {
		var tErr error
		next, tErr = machines.TransitionSLOStatus(current, event)
		addStateTransition(c, string(current), string(next), string(event), tErr)
		return instrument.FromExternal(tErr)
	})
	return next, err
}

func (s *SLOManagementService) transitionOverrideInRole(ctx context.Context, current contracts.OverrideStatus, event machines.OverrideEvent) (contracts.OverrideStatus, error) {
	var next contracts.OverrideStatus
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "slo-management", Role: "machine", Op: "override_lifecycle", MinDepth: instrument.D1,
	}, func(c context.Context) error {
		var tErr error
		next, tErr = machines.TransitionOverrideStatus(current, event)
		addStateTransition(c, string(current), string(next), string(event), tErr)
		return instrument.FromExternal(tErr)
	})
	return next, err
}

func checkExpectedVersion(actual int64, expected int64) error {
	if expected <= 0 {
		return instrument.FromExternal(contracts.NewDomainError(contracts.DomainErrValidation, "SLO-VER-REQ", "expected version is required"))
	}
	if actual != expected {
		return instrument.FromExternal(contracts.NewDomainError(contracts.DomainErrPreconditionFailed, "SLO-VER-STALE", "resource version changed since read"))
	}
	return nil
}

func addValidationResult(ctx context.Context, err error) {
	instrument.AddEvent(ctx, "validation.result", attribute.String("outcome", outcomeOf(err)))
}

func addWorkflowStep(ctx context.Context, step string, err error) {
	instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", step), attribute.String("outcome", outcomeOf(err)))
}

func addStateTransition(ctx context.Context, from string, to string, event string, err error) {
	instrument.AddEvent(ctx, "state.transition", attribute.String("from", from), attribute.String("to", to),
		attribute.String("event", event), attribute.String("guard.result", outcomeOf(err)))
}

func outcomeOf(err error) string {
	if err != nil {
		return "rejected"
	}
	return "passed"
}

func addRecovered(ctx context.Context, err error, kind string) {
	var origin interface{ OriginSpanID() string }
	if stderrors.As(err, &origin) {
		instrument.AddEvent(ctx, "error.recovered",
			attribute.String("app.error.origin_span_id", origin.OriginSpanID()), attribute.String("recovery.kind", kind))
	}
}

func isPortNotFound(err error) bool {
	var pe *kernel.PortError
	return stderrors.As(err, &pe) && pe.Kind == kernel.PortErrorNotFound
}

func mapPortErr(err error) error {
	if err == nil {
		return nil
	}
	var pe *kernel.PortError
	if !stderrors.As(err, &pe) {
		return instrument.FromExternal(err)
	}
	kind := mapPortKindToDomainKind(pe.Kind)
	return instrument.FromExternal(&contracts.DomainError{Kind: kind, RuleID: "SLO-PORT", Message: pe.Message, Cause: err})
}

func mapPortKindToDomainKind(k kernel.PortErrorKind) contracts.DomainErrorKind {
	switch k {
	case kernel.PortErrorNotFound:
		return contracts.DomainErrNotFound
	case kernel.PortErrorConflict:
		return contracts.DomainErrConflict
	case kernel.PortErrorRejected:
		return contracts.DomainErrRuleViolated
	case kernel.PortErrorUnavailable:
		return contracts.DomainErrDependencyUnavailable
	default:
		return contracts.DomainErrInternal
	}
}

type outboxInput struct {
	TenantID string
	AggType  string
	AggID    string
	AggVer   int64
	EvtType  string
	Payload  any
	Now      time.Time
}

func (s *SLOManagementService) buildLifecycleOutbox(slo contracts.SLODefinition, now time.Time) (contracts.OutboxEvent, error) {
	payload := struct {
		Subject     string `json:"subject"`
		TenantID    string `json:"tenantId"`
		ServiceName string `json:"serviceName"`
		Status      string `json:"status"`
		Version     int64  `json:"version"`
	}{Subject: slo.PublicID, TenantID: slo.TenantID, ServiceName: slo.ServiceName, Status: string(slo.Status), Version: slo.Version}
	return s.marshalOutbox(outboxInput{TenantID: slo.TenantID, AggType: "slo_definitions", AggID: slo.ID, AggVer: slo.Version, EvtType: "slo-management.slo.lifecycle.v1", Payload: payload, Now: now})
}

func (s *SLOManagementService) buildEvalOutboxEvents(slo contracts.SLODefinition, plan workflows.EvaluationPlan, now time.Time) ([]contracts.OutboxEvent, error) {
	evalPayload := struct {
		Subject            string `json:"subject"`
		TenantID           string `json:"tenantId"`
		SLOID              string `json:"sloId"`
		ServiceName        string `json:"serviceName"`
		BudgetState        string `json:"budgetState"`
		BurnClassification string `json:"burnClassification"`
		RemainingBudgetPpm int64  `json:"remainingBudgetPpm"`
	}{
		Subject: plan.Evaluation.PublicID, TenantID: slo.TenantID, SLOID: slo.ID, ServiceName: slo.ServiceName,
		BudgetState: string(plan.Evaluation.BudgetState), BurnClassification: string(plan.Evaluation.BurnClassification),
		RemainingBudgetPpm: plan.Evaluation.RemainingBudgetPpm,
	}
	evalEvt, err := s.marshalOutbox(outboxInput{TenantID: slo.TenantID, AggType: "slo_evaluations", AggID: plan.Evaluation.ID, AggVer: 1, EvtType: "slo-management.budget.evaluated.v1", Payload: evalPayload, Now: now})
	if err != nil {
		return nil, err
	}
	evts := []contracts.OutboxEvent{evalEvt}
	if plan.ShouldFreeze || plan.ShouldRecoverFreeze {
		frzEvt, fErr := s.buildFreezeOutbox(slo, plan, now)
		if fErr != nil {
			return nil, fErr
		}
		evts = append(evts, frzEvt)
	}
	return evts, nil
}

func (s *SLOManagementService) buildFreezeOutbox(slo contracts.SLODefinition, plan workflows.EvaluationPlan, now time.Time) (contracts.OutboxEvent, error) {
	status := string(contracts.FreezeStatusActive)
	if plan.ShouldRecoverFreeze {
		status = string(contracts.FreezeStatusRecovered)
	}
	payload := struct {
		Subject     string `json:"subject"`
		TenantID    string `json:"tenantId"`
		SLOID       string `json:"sloId"`
		ServiceName string `json:"serviceName"`
		FreezeMode  string `json:"freezeMode"`
		Status      string `json:"status"`
	}{Subject: slo.PublicID, TenantID: slo.TenantID, SLOID: slo.ID, ServiceName: slo.ServiceName, FreezeMode: string(slo.FreezeMode), Status: status}
	return s.marshalOutbox(outboxInput{TenantID: slo.TenantID, AggType: "error_budget_freezes", AggID: slo.ID, AggVer: slo.Version + 1, EvtType: "slo-management.freeze.updated.v1", Payload: payload, Now: now})
}

func (s *SLOManagementService) buildDispatchOutbox(d contracts.AlertDispatch, now time.Time) (contracts.OutboxEvent, error) {
	payload := struct {
		Subject     string `json:"subject"`
		TenantID    string `json:"tenantId"`
		SLOID       string `json:"sloId"`
		Channel     string `json:"channel"`
		Severity    string `json:"severity"`
		Status      string `json:"status"`
		ExternalRef string `json:"externalRef"`
	}{
		Subject: d.PublicID, TenantID: d.TenantID, SLOID: d.SLOID, Channel: string(d.Channel),
		Severity: string(d.Severity), Status: string(d.Status), ExternalRef: d.ExternalRef,
	}
	return s.marshalOutbox(outboxInput{TenantID: d.TenantID, AggType: "slo_alert_dispatches", AggID: d.ID, AggVer: d.Version, EvtType: "slo-management.burn.alert.dispatched.v1", Payload: payload, Now: now})
}

func (s *SLOManagementService) buildOverrideCreatedOutbox(ov contracts.BudgetOverride, now time.Time) (contracts.OutboxEvent, error) {
	payload := struct {
		Subject      string    `json:"subject"`
		TenantID     string    `json:"tenantId"`
		SLOID        string    `json:"sloId"`
		ServiceName  string    `json:"serviceName"`
		ApproverRole string    `json:"approverRole"`
		ExpiresAt    time.Time `json:"expiresAt"`
	}{Subject: ov.PublicID, TenantID: ov.TenantID, SLOID: ov.SLOID, ServiceName: ov.ServiceName, ApproverRole: ov.ApproverRole, ExpiresAt: ov.ExpiresAt}
	return s.marshalOutbox(outboxInput{TenantID: ov.TenantID, AggType: "budget_overrides", AggID: ov.ID, AggVer: ov.Version, EvtType: "slo-management.override.created.v1", Payload: payload, Now: now})
}

func (s *SLOManagementService) buildOverrideConsumedOutbox(ov contracts.BudgetOverride, now time.Time) (contracts.OutboxEvent, error) {
	payload := struct {
		Subject      string `json:"subject"`
		TenantID     string `json:"tenantId"`
		SLOID        string `json:"sloId"`
		ServiceName  string `json:"serviceName"`
		DeploymentID string `json:"deploymentId"`
		Status       string `json:"status"`
	}{Subject: ov.PublicID, TenantID: ov.TenantID, SLOID: ov.SLOID, ServiceName: ov.ServiceName, DeploymentID: ov.DeploymentID, Status: string(ov.Status)}
	return s.marshalOutbox(outboxInput{TenantID: ov.TenantID, AggType: "budget_overrides", AggID: ov.ID, AggVer: ov.Version, EvtType: "slo-management.override.consumed.v1", Payload: payload, Now: now})
}

func (s *SLOManagementService) buildScorecardOutbox(sc contracts.MonthlyScorecard, now time.Time) (contracts.OutboxEvent, error) {
	payload := struct {
		Subject       string `json:"subject"`
		TenantID      string `json:"tenantId"`
		PeriodMonth   string `json:"periodMonth"`
		ServiceCount  int    `json:"serviceCount"`
		MetCount      int    `json:"metCount"`
		BreachedCount int    `json:"breachedCount"`
	}{
		Subject: sc.PublicID, TenantID: sc.TenantID, PeriodMonth: sc.PeriodMonth,
		ServiceCount: sc.ServiceCount, MetCount: sc.MetCount, BreachedCount: sc.BreachedCount,
	}
	return s.marshalOutbox(outboxInput{TenantID: sc.TenantID, AggType: "slo_monthly_scorecards", AggID: sc.ID, AggVer: 1, EvtType: "slo-management.scorecard.generated.v1", Payload: payload, Now: now})
}

func (s *SLOManagementService) marshalOutbox(in outboxInput) (contracts.OutboxEvent, error) {
	raw, err := contracts.MarshalOutboxPayload(in.Payload)
	if err != nil {
		return contracts.OutboxEvent{}, instrument.NewError("PortErrorInternal", "marshal outbox payload failed", err)
	}
	return contracts.OutboxEvent{
		ID: s.deps.IDGen.NewUUID(), TenantID: in.TenantID, AggregateType: in.AggType, AggregateID: in.AggID,
		AggregateVersion: in.AggVer, EventType: in.EvtType, SchemaVersion: "v1", PayloadJSON: raw, OccurredAt: in.Now,
	}, nil
}
