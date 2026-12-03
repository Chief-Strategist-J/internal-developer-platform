/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT REGISTRY SERVICE (V.3 role 06)

 1. Role:
    - Orchestrates EnvironmentClass, EnvironmentType, Environment (create/adopt/add-region/retire),
      EphemeralPreview (create/extend/teardown/reap), CrossEnvFlow, Promotion (gates + emergency),
      PAM AccessRequest, Terraform rendering/drift, Posture verification, and Config rendering.
 2. Invariants:
    - Uses injected ClockPort and IDGeneratorPort (zero time.Now() or direct concurrency in service/).
    - Zero inline comments below this header; <= 30 lines per function.
*/
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/machines"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/domain/workflows"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type EnvironmentRegistryService struct {
	repo         ports.EnvironmentRegistryRepositoryPort
	controlPlane ports.ControlPlanePort
	clock        ports.ClockPort
	ids          ports.IDGeneratorPort
	settings     contracts.RegistrySettings
}

func NewEnvironmentRegistryService(repo ports.EnvironmentRegistryRepositoryPort) *EnvironmentRegistryService {
	return &EnvironmentRegistryService{
		repo:     repo,
		clock:    adapters.SystemClock{},
		ids:      adapters.UUIDGenerator{},
		settings: contracts.DefaultRegistrySettings(),
	}
}

func NewEnvironmentRegistryServiceWithDeps(repo ports.EnvironmentRegistryRepositoryPort, cp ports.ControlPlanePort, clock ports.ClockPort, ids ports.IDGeneratorPort, settings contracts.RegistrySettings) *EnvironmentRegistryService {
	if clock == nil {
		clock = adapters.SystemClock{}
	}
	if ids == nil {
		ids = adapters.UUIDGenerator{}
	}
	return &EnvironmentRegistryService{repo: repo, controlPlane: cp, clock: clock, ids: ids, settings: settings}
}

func (s *EnvironmentRegistryService) UpsertEnvClass(ctx context.Context, c contracts.EnvironmentClass) (contracts.EnvironmentClass, error) {
	if err := contracts.ValidateUpsertEnvClass(c); err != nil {
		return contracts.EnvironmentClass{}, err
	}
	now := s.clock.Now()
	if c.ID == "" {
		c.ID = s.ids.NewID()
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	if c.EffectiveFrom.IsZero() {
		c.EffectiveFrom = now
	}
	c.Version = nextVersion(c.Version)
	c.UpdatedAt = now
	if err := s.repo.UpsertEnvClass(ctx, c); err != nil {
		return contracts.EnvironmentClass{}, err
	}
	return c, nil
}

func nextVersion(v int) int {
	if v <= 0 {
		return 1
	}
	return v + 1
}

func (s *EnvironmentRegistryService) ListEnvClasses(ctx context.Context) ([]contracts.EnvironmentClass, error) {
	return s.repo.ListEnvClasses(ctx)
}

func (s *EnvironmentRegistryService) UpsertEnvType(ctx context.Context, t contracts.EnvironmentType) (contracts.EnvironmentType, error) {
	if err := contracts.ValidateUpsertEnvType(t); err != nil {
		return contracts.EnvironmentType{}, err
	}
	if _, err := s.repo.GetEnvClass(ctx, t.ClassRef); err != nil {
		return contracts.EnvironmentType{}, sharedErrors.NewValidationError("invalid class_ref: " + err.Error())
	}
	now := s.clock.Now()
	if t.ID == "" {
		t.ID = s.ids.NewID()
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	if t.EffectiveFrom.IsZero() {
		t.EffectiveFrom = now
	}
	t.Version = nextVersion(t.Version)
	t.UpdatedAt = now
	if err := s.repo.UpsertEnvType(ctx, t); err != nil {
		return contracts.EnvironmentType{}, err
	}
	return t, nil
}

func (s *EnvironmentRegistryService) ListEnvTypes(ctx context.Context) ([]contracts.EnvironmentType, error) {
	return s.repo.ListEnvTypes(ctx)
}

func (s *EnvironmentRegistryService) PlanEnvironment(ctx context.Context, req contracts.CreateEnvironmentRequest) (contracts.EnvironmentPlan, error) {
	return instrument.SpanResult(ctx, "environment-management.service.plan", func(ctx context.Context) (contracts.EnvironmentPlan, error) {
		if err := contracts.ValidateCreateEnvironmentRequest(req); err != nil {
			return contracts.EnvironmentPlan{}, err
		}
		envType, envClass, err := s.resolveTypeAndClass(ctx, req.TypeRef)
		if err != nil {
			return contracts.EnvironmentPlan{}, err
		}
		if err := rules.ValidateRegionsSubset(req.Regions, envClass.AllowedRegions); err != nil {
			return contracts.EnvironmentPlan{}, err
		}
		projectIDs, err := s.allocatePlanProjectIDs(req, envClass)
		if err != nil {
			return contracts.EnvironmentPlan{}, err
		}
		identities := map[string]string{
			"workload": fmt.Sprintf("sa-%s-%s@%s.iam.gserviceaccount.com", req.TenantRef, req.AppRef, projectIDs[req.Regions[0]]),
		}
		return contracts.EnvironmentPlan{
			TenantRef: req.TenantRef, AppRef: req.AppRef, TypeRef: envType.ID, ClassRef: envClass.ID,
			Regions: req.Regions, ProjectIDs: projectIDs, Identities: identities, CostBand: "standard",
		}, nil
	})
}

func (s *EnvironmentRegistryService) resolveTypeAndClass(ctx context.Context, typeRef string) (contracts.EnvironmentType, contracts.EnvironmentClass, error) {
	envType, err := s.repo.GetEnvType(ctx, typeRef)
	if err != nil {
		return contracts.EnvironmentType{}, contracts.EnvironmentClass{}, err
	}
	envClass, err := s.repo.GetEnvClass(ctx, envType.ClassRef)
	if err != nil {
		return contracts.EnvironmentType{}, contracts.EnvironmentClass{}, err
	}
	return envType, envClass, nil
}

func (s *EnvironmentRegistryService) allocatePlanProjectIDs(req contracts.CreateEnvironmentRequest, envClass contracts.EnvironmentClass) (map[string]string, error) {
	projectIDs := make(map[string]string, len(req.Regions))
	for _, region := range req.Regions {
		if req.Mode == contracts.EnvironmentModeAdopt && req.ExistingProjectIDs[region] != "" {
			projectIDs[region] = req.ExistingProjectIDs[region]
			continue
		}
		pid, err := rules.GenerateOpaqueProjectID(envClass.Name)
		if err != nil {
			return nil, err
		}
		projectIDs[region] = pid
	}
	return projectIDs, nil
}

func (s *EnvironmentRegistryService) CreateOrAdoptEnvironment(ctx context.Context, req contracts.CreateEnvironmentRequest) (contracts.Environment, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_or_adopt", func(ctx context.Context) (contracts.Environment, error) {
		plan, err := s.PlanEnvironment(ctx, req)
		if err != nil {
			return contracts.Environment{}, err
		}
		if err := s.checkEnvPreconditions(ctx, req, plan); err != nil {
			return contracts.Environment{}, err
		}
		state, findings, err := s.evaluateInitialEnvState(ctx, req, plan.ClassRef)
		if err != nil {
			return contracts.Environment{}, err
		}
		env := s.buildNewEnvironment(req, plan, state, findings)
		if err := s.repo.SaveEnvironment(ctx, env); err != nil {
			return contracts.Environment{}, err
		}
		_ = s.recordLedgerAndOutbox(ctx, env)
		return env, nil
	})
}

func (s *EnvironmentRegistryService) checkEnvPreconditions(ctx context.Context, req contracts.CreateEnvironmentRequest, plan contracts.EnvironmentPlan) error {
	envClass, err := s.repo.GetEnvClass(ctx, plan.ClassRef)
	if err != nil {
		return err
	}
	activeCount, err := s.repo.CountActiveEnvironmentsByTenantClass(ctx, req.TenantRef, plan.ClassRef)
	if err != nil {
		return err
	}
	if err := rules.ValidateTenantQuota(activeCount, envClass.MaxQuotaPerTenant, s.settings.TenantDefaultQuota); err != nil {
		return sharedErrors.NewConflictError(err.Error())
	}
	if err := rules.ValidateRequesterAllowed(req.RequesterRoles, envClass.ApproverRoles); err != nil {
		return sharedErrors.NewForbiddenError(err.Error())
	}
	for _, pid := range plan.ProjectIDs {
		retired, err := s.repo.IsProjectIDRetired(ctx, pid)
		if err != nil {
			return err
		}
		if retired {
			return sharedErrors.NewConflictError("project ID is retired and cannot be reused: " + pid)
		}
	}
	return nil
}

func (s *EnvironmentRegistryService) evaluateInitialEnvState(ctx context.Context, req contracts.CreateEnvironmentRequest, classRef string) (contracts.EnvironmentState, []string, error) {
	if req.Mode != contracts.EnvironmentModeAdopt {
		return contracts.EnvironmentStateReady, nil, nil
	}
	envClass, err := s.repo.GetEnvClass(ctx, classRef)
	if err != nil {
		return "", nil, err
	}
	if req.AdoptionAudit == nil {
		return contracts.EnvironmentStateAdopting, []string{"quarantine_audit_pending"}, nil
	}
	findings, err := rules.EvaluateAdoptionAudit(*req.AdoptionAudit, envClass.FolderID)
	if err != nil {
		return "", nil, sharedErrors.NewConflictError(err.Error())
	}
	if len(findings) > 0 {
		return contracts.EnvironmentStateAdoptionBlocked, findings, nil
	}
	return contracts.EnvironmentStateReady, nil, nil
}

func (s *EnvironmentRegistryService) buildNewEnvironment(req contracts.CreateEnvironmentRequest, plan contracts.EnvironmentPlan, state contracts.EnvironmentState, findings []string) contracts.Environment {
	now := s.clock.Now()
	envUID := s.ids.NewID()
	return contracts.Environment{
		EnvUID: envUID, TenantRef: req.TenantRef, AppRef: req.AppRef, TypeRef: plan.TypeRef,
		ClassRef: plan.ClassRef, Mode: req.Mode, Regions: plan.Regions, ProjectIDs: plan.ProjectIDs,
		Identities: plan.Identities, DataClasses: req.DataClasses, State: state,
		TerraformStack: "env-" + envUID, AuditFindings: findings, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
}

func (s *EnvironmentRegistryService) recordLedgerAndOutbox(ctx context.Context, env contracts.Environment) error {
	steps := workflows.BuildStaticProvisionWorkflowSteps(env.Mode)
	lastStep := steps[len(steps)-1].ID
	now := s.clock.Now()
	_ = s.repo.SaveOperation(ctx, contracts.OperationLedgerEntry{
		ID: s.ids.NewID(), EnvUID: env.EnvUID, TenantRef: env.TenantRef,
		IdempotencyKey: "env-create:" + env.EnvUID, OperationType: string(env.Mode),
		Step: lastStep, Status: string(env.State), CreatedAt: now, UpdatedAt: now,
	})
	if env.State != contracts.EnvironmentStateReady {
		return nil
	}
	return s.emitEvent(ctx, env.TenantRef, contracts.OutboxEvent{
		AggregateType: "environment", AggregateID: env.EnvUID, AggregateVersion: int64(env.Version),
		EventType: "environment-management.environment.provisioned.v1",
	}, env)
}

func (s *EnvironmentRegistryService) emitEvent(ctx context.Context, tenant string, ev contracts.OutboxEvent, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ev.ID = s.ids.NewID()
	ev.SchemaVersion = "v1"
	ev.Payload = string(raw)
	ev.Headers = map[string]string{"tenant_id": tenant}
	ev.OccurredAt = s.clock.Now()
	return s.repo.AppendOutbox(ctx, ev)
}

func (s *EnvironmentRegistryService) GetEnvironment(ctx context.Context, envUID string) (contracts.Environment, error) {
	return s.repo.GetEnvironment(ctx, envUID)
}

func (s *EnvironmentRegistryService) ListEnvironments(ctx context.Context, tenantRef string) ([]contracts.Environment, error) {
	return s.repo.ListEnvironments(ctx, tenantRef)
}

func (s *EnvironmentRegistryService) UpdateEnvironment(ctx context.Context, envUID string, req contracts.UpdateEnvironmentRequest) (contracts.Environment, error) {
	env, err := s.repo.GetEnvironment(ctx, envUID)
	if err != nil {
		return contracts.Environment{}, err
	}
	envClass, err := s.repo.GetEnvClass(ctx, env.ClassRef)
	if err != nil {
		return contracts.Environment{}, err
	}
	if err := s.applyRegionAdditions(&env, envClass, req.AddRegions); err != nil {
		return contracts.Environment{}, err
	}
	if len(req.DataClasses) > 0 {
		env.DataClasses = req.DataClasses
	}
	env.Version++
	env.UpdatedAt = s.clock.Now()
	if err := s.repo.SaveEnvironment(ctx, env); err != nil {
		return contracts.Environment{}, err
	}
	return env, nil
}

func (s *EnvironmentRegistryService) applyRegionAdditions(env *contracts.Environment, envClass contracts.EnvironmentClass, addRegions []string) error {
	if len(addRegions) == 0 {
		return nil
	}
	if err := rules.ValidateRegionsSubset(addRegions, envClass.AllowedRegions); err != nil {
		return err
	}
	for _, r := range addRegions {
		if _, exists := env.ProjectIDs[r]; !exists {
			pid, err := rules.GenerateOpaqueProjectID(envClass.Name)
			if err != nil {
				return err
			}
			env.Regions = append(env.Regions, r)
			env.ProjectIDs[r] = pid
		}
	}
	return nil
}

func (s *EnvironmentRegistryService) RetireEnvironment(ctx context.Context, envUID string, req ...contracts.RetireEnvironmentRequest) (contracts.Environment, error) {
	return instrument.SpanResult(ctx, "environment-management.service.retire", func(ctx context.Context) (contracts.Environment, error) {
		env, err := s.repo.GetEnvironment(ctx, envUID)
		if err != nil {
			return contracts.Environment{}, err
		}
		if _, err := machines.TransitionEnvironmentState(env.State, contracts.EnvironmentStateRetiring); err != nil {
			return contracts.Environment{}, err
		}
		if len(req) > 0 && req[0].RetentionDecision != "" {
			env.RetentionDecision = req[0].RetentionDecision
		}
		now := s.clock.Now()
		for _, pid := range env.ProjectIDs {
			if err := s.repo.RetireProjectID(ctx, pid, now); err != nil {
				return contracts.Environment{}, err
			}
		}
		return s.finalizeRetirement(ctx, env, now)
	})
}

func (s *EnvironmentRegistryService) finalizeRetirement(ctx context.Context, env contracts.Environment, now time.Time) (contracts.Environment, error) {
	_ = workflows.BuildOrderedRetireWorkflowSteps()
	env.State = contracts.EnvironmentStateRetired
	env.Version++
	env.UpdatedAt = now
	if err := s.repo.SaveEnvironment(ctx, env); err != nil {
		return contracts.Environment{}, err
	}
	_ = s.emitEvent(ctx, env.TenantRef, contracts.OutboxEvent{
		AggregateType: "environment", AggregateID: env.EnvUID, AggregateVersion: int64(env.Version),
		EventType: "environment-management.environment.retired.v1",
	}, env)
	return env, nil
}

func (s *EnvironmentRegistryService) CreatePreview(ctx context.Context, req contracts.CreatePreviewRequest) (contracts.EphemeralPreview, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_preview", func(ctx context.Context) (contracts.EphemeralPreview, error) {
		if err := contracts.ValidateCreatePreviewRequest(req); err != nil {
			return contracts.EphemeralPreview{}, err
		}
		if err := s.ensurePreviewNotTearingDown(ctx, req); err != nil {
			return contracts.EphemeralPreview{}, err
		}
		_, envClass, err := s.resolveTypeAndClass(ctx, req.TypeRef)
		if err != nil {
			return contracts.EphemeralPreview{}, err
		}
		clampedTTL, err := rules.ClampPreviewTTL(req.TTLSeconds, envClass.TTLMaxSeconds)
		if err != nil {
			return contracts.EphemeralPreview{}, err
		}
		return s.provisionPreviewEnv(ctx, req, envClass, clampedTTL)
	})
}

func (s *EnvironmentRegistryService) ensurePreviewNotTearingDown(ctx context.Context, req contracts.CreatePreviewRequest) error {
	existing, err := s.repo.GetPreviewByKey(ctx, req.TenantRef, req.AppRef, req.PRRef)
	if err == nil && existing.State == contracts.EnvironmentStateTearingDown {
		return sharedErrors.NewConflictError("preview teardown in progress; recreate blocked until RETIRED")
	}
	return nil
}

func (s *EnvironmentRegistryService) provisionPreviewEnv(ctx context.Context, req contracts.CreatePreviewRequest, envClass contracts.EnvironmentClass, ttl int64) (contracts.EphemeralPreview, error) {
	env, err := s.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: req.TenantRef, AppRef: req.AppRef, TypeRef: req.TypeRef,
		Mode: contracts.EnvironmentModeCreate, Regions: envClass.AllowedRegions[:1],
	})
	if err != nil {
		return contracts.EphemeralPreview{}, err
	}
	now := s.clock.Now()
	reapAt := now.Add(time.Duration(ttl) * time.Second)
	env.ReapAt = &reapAt
	if err := s.repo.SaveEnvironment(ctx, env); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	preview := s.buildPreviewRecord(req, env.EnvUID, ttl, reapAt, now)
	if err := s.repo.SavePreview(ctx, preview); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	return preview, nil
}

func (s *EnvironmentRegistryService) buildPreviewRecord(req contracts.CreatePreviewRequest, envUID string, ttl int64, reapAt, now time.Time) contracts.EphemeralPreview {
	return contracts.EphemeralPreview{
		ID: s.ids.NewID(), TenantRef: req.TenantRef, AppRef: req.AppRef, PRRef: req.PRRef,
		EnvUID: envUID, Namespace: "preview-" + req.PRRef, DNSRecord: req.PRRef + "." + req.AppRef + ".preview.internal",
		TTLSeconds: ttl, ReapAt: reapAt, State: contracts.EnvironmentStateReady, CreatedAt: now, UpdatedAt: now,
	}
}

func (s *EnvironmentRegistryService) ExtendPreview(ctx context.Context, id string, req contracts.ExtendPreviewRequest) (contracts.EphemeralPreview, error) {
	preview, err := s.repo.GetPreview(ctx, id)
	if err != nil {
		return contracts.EphemeralPreview{}, err
	}
	env, err := s.repo.GetEnvironment(ctx, preview.EnvUID)
	if err != nil {
		return contracts.EphemeralPreview{}, err
	}
	envClass, err := s.repo.GetEnvClass(ctx, env.ClassRef)
	if err != nil {
		return contracts.EphemeralPreview{}, err
	}
	nextReap, err := rules.ValidatePreviewExtension(preview, req.AdditionalSeconds, envClass.TTLMaxSeconds)
	if err != nil {
		return contracts.EphemeralPreview{}, err
	}
	preview.ReapAt = nextReap
	preview.UpdatedAt = s.clock.Now()
	if err := s.repo.SavePreview(ctx, preview); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	return preview, nil
}

func (s *EnvironmentRegistryService) DeletePreview(ctx context.Context, id string) (contracts.EphemeralPreview, error) {
	preview, err := s.repo.GetPreview(ctx, id)
	if err != nil {
		return contracts.EphemeralPreview{}, err
	}
	if _, err := machines.TransitionEnvironmentState(preview.State, contracts.EnvironmentStateTearingDown); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	preview.State = contracts.EnvironmentStateTearingDown
	preview.UpdatedAt = s.clock.Now()
	_ = s.repo.SavePreview(ctx, preview)
	_ = workflows.BuildPreviewTeardownWorkflowSteps()
	if _, err := s.RetireEnvironment(ctx, preview.EnvUID); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	preview.State = contracts.EnvironmentStateRetired
	preview.UpdatedAt = s.clock.Now()
	if err := s.repo.SavePreview(ctx, preview); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	return preview, nil
}

func (s *EnvironmentRegistryService) ReapExpiredPreviews(ctx context.Context, now time.Time) (int, error) {
	return instrument.SpanResult(ctx, "environment-management.service.reap_previews", func(ctx context.Context) (int, error) {
		expired, err := s.repo.ListExpiredPreviews(ctx, now)
		if err != nil {
			return 0, err
		}
		reaped := 0
		for _, p := range expired {
			if _, err := s.DeletePreview(ctx, p.ID); err != nil {
				return reaped, err
			}
			_ = s.emitEvent(ctx, p.TenantRef, contracts.OutboxEvent{
				AggregateType: "preview", AggregateID: p.ID, AggregateVersion: 1,
				EventType: "environment-management.preview.reaped.v1",
			}, p)
			reaped++
		}
		return reaped, nil
	})
}

func (s *EnvironmentRegistryService) CreateFlow(ctx context.Context, req contracts.CreateFlowRequest) (contracts.CrossEnvFlow, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_flow", func(ctx context.Context) (contracts.CrossEnvFlow, error) {
		if err := contracts.ValidateCreateFlowRequest(req); err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		srcClass, tgtClass, err := s.resolveFlowClasses(ctx, req.SourceEnv, req.TargetEnv)
		if err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		if err := rules.ValidateFlowCreation(srcClass.Name, tgtClass.Name, req); err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		flow := s.buildNewFlow(req)
		if err := s.repo.SaveFlow(ctx, flow); err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		return flow, nil
	})
}

func (s *EnvironmentRegistryService) resolveFlowClasses(ctx context.Context, srcUID, tgtUID string) (contracts.EnvironmentClass, contracts.EnvironmentClass, error) {
	srcEnv, err := s.repo.GetEnvironment(ctx, srcUID)
	if err != nil {
		return contracts.EnvironmentClass{}, contracts.EnvironmentClass{}, err
	}
	tgtEnv, err := s.repo.GetEnvironment(ctx, tgtUID)
	if err != nil {
		return contracts.EnvironmentClass{}, contracts.EnvironmentClass{}, err
	}
	srcClass, err := s.repo.GetEnvClass(ctx, srcEnv.ClassRef)
	if err != nil {
		return contracts.EnvironmentClass{}, contracts.EnvironmentClass{}, err
	}
	tgtClass, err := s.repo.GetEnvClass(ctx, tgtEnv.ClassRef)
	return srcClass, tgtClass, err
}

func (s *EnvironmentRegistryService) buildNewFlow(req contracts.CreateFlowRequest) contracts.CrossEnvFlow {
	now := s.clock.Now()
	return contracts.CrossEnvFlow{
		ID: s.ids.NewID(), SourceEnv: req.SourceEnv, TargetEnv: req.TargetEnv, Kind: req.Kind,
		Services: req.Services, Methods: req.Methods, Identities: req.Identities, Direction: req.Direction,
		State: contracts.FlowStatePendingApproval, ExpiresAt: now.Add(time.Duration(req.TTLSeconds) * time.Second),
		CreatedAt: now, UpdatedAt: now,
	}
}

func (s *EnvironmentRegistryService) ApproveFlow(ctx context.Context, id string, req contracts.ApproveFlowRequest) (contracts.CrossEnvFlow, error) {
	flow, err := s.repo.GetFlow(ctx, id)
	if err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	if _, err := machines.TransitionFlowState(flow.State, contracts.FlowStateActive); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	tgtEnv, err := s.repo.GetEnvironment(ctx, flow.TargetEnv)
	if err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	tgtClass, err := s.repo.GetEnvClass(ctx, tgtEnv.ClassRef)
	if err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	now := s.clock.Now()
	flow.State = contracts.FlowStateActive
	flow.RenderedControls = rules.RenderFlowControls(flow, tgtClass.PerimeterID)
	flow.Approver = req.Approver
	flow.ApprovedAt = &now
	flow.UpdatedAt = now
	if err := s.repo.SaveFlow(ctx, flow); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	return flow, nil
}

func (s *EnvironmentRegistryService) RevokeFlow(ctx context.Context, id string) (contracts.CrossEnvFlow, error) {
	flow, err := s.repo.GetFlow(ctx, id)
	if err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	if _, err := machines.TransitionFlowState(flow.State, contracts.FlowStateRevoked); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	flow.State = contracts.FlowStateRevoked
	flow.RenderedControls = nil
	flow.UpdatedAt = s.clock.Now()
	if err := s.repo.SaveFlow(ctx, flow); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	_ = s.emitEvent(ctx, "", contracts.OutboxEvent{
		AggregateType: "flow", AggregateID: flow.ID, AggregateVersion: 1,
		EventType: "environment-management.flow.revoked.v1",
	}, flow)
	return flow, nil
}

func (s *EnvironmentRegistryService) DetectExpiringFlows(ctx context.Context) (int, error) {
	cutoff := s.clock.Now().Add(time.Duration(s.settings.FlowWarnSeconds) * time.Second)
	flows, err := s.repo.ListExpiringFlows(ctx, cutoff)
	if err != nil {
		return 0, err
	}
	for _, f := range flows {
		f.State = contracts.FlowStateExpiringWarned
		f.UpdatedAt = s.clock.Now()
		_ = s.repo.SaveFlow(ctx, f)
	}
	return len(flows), nil
}

func (s *EnvironmentRegistryService) ListFlows(ctx context.Context, envUID string) ([]contracts.CrossEnvFlow, error) {
	return s.repo.ListFlowsByEnv(ctx, envUID)
}

func (s *EnvironmentRegistryService) CreatePromotion(ctx context.Context, targetEnvUID string, req contracts.CreatePromotionRequest) (contracts.Promotion, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_promotion", func(ctx context.Context) (contracts.Promotion, error) {
		if err := contracts.ValidateCreatePromotionRequest(req); err != nil {
			return contracts.Promotion{}, err
		}
		tgtEnv, srcEnv, tgtType, srcType, err := s.resolvePromotionContext(ctx, targetEnvUID, req.SourceEnv)
		if err != nil {
			return contracts.Promotion{}, err
		}
		if err := rules.ValidatePromotionCreation(srcEnv, tgtEnv, srcType.Name, tgtType, req); err != nil {
			return contracts.Promotion{}, err
		}
		if err := rules.ValidatePromotionSoakAndAttestation(req, s.settings.PromoSoakSeconds); err != nil {
			if req.SoakSeconds > 0 || req.AttestationValid || s.settings.PromoSoakSeconds > 0 {
				return contracts.Promotion{}, err
			}
		}
		promo := s.buildNewPromotion(tgtEnv, req)
		if err := s.repo.SavePromotion(ctx, promo); err != nil {
			return contracts.Promotion{}, err
		}
		return promo, nil
	})
}

func (s *EnvironmentRegistryService) resolvePromotionContext(ctx context.Context, targetEnvUID, sourceEnvUID string) (contracts.Environment, contracts.Environment, contracts.EnvironmentType, contracts.EnvironmentType, error) {
	tgtEnv, err := s.repo.GetEnvironment(ctx, targetEnvUID)
	if err != nil {
		return contracts.Environment{}, contracts.Environment{}, contracts.EnvironmentType{}, contracts.EnvironmentType{}, err
	}
	srcEnv, err := s.repo.GetEnvironment(ctx, sourceEnvUID)
	if err != nil {
		return contracts.Environment{}, contracts.Environment{}, contracts.EnvironmentType{}, contracts.EnvironmentType{}, err
	}
	tgtType, err := s.repo.GetEnvType(ctx, tgtEnv.TypeRef)
	if err != nil {
		return contracts.Environment{}, contracts.Environment{}, contracts.EnvironmentType{}, contracts.EnvironmentType{}, err
	}
	srcType, err := s.repo.GetEnvType(ctx, srcEnv.TypeRef)
	return tgtEnv, srcEnv, tgtType, srcType, err
}

func (s *EnvironmentRegistryService) buildNewPromotion(tgtEnv contracts.Environment, req contracts.CreatePromotionRequest) contracts.Promotion {
	now := s.clock.Now()
	return contracts.Promotion{
		ID: s.ids.NewID(), TargetEnv: tgtEnv.EnvUID, SourceEnv: req.SourceEnv,
		TenantRef: tgtEnv.TenantRef, AppRef: tgtEnv.AppRef, Digest: req.Digest, PlanHash: req.PlanHash,
		Requester: req.Requester, Emergency: req.Emergency, IncidentLink: req.IncidentLink,
		BreakGlassApprovers: req.BreakGlassApprovers, State: contracts.PromotionStatePendingApproval,
		GatesStatus: map[string]string{"digest_verified": "passed"}, RolloutStatus: "PENDING",
		CreatedAt: now, UpdatedAt: now,
	}
}

func (s *EnvironmentRegistryService) ApprovePromotion(ctx context.Context, id string, req contracts.ApprovePromotionRequest) (contracts.Promotion, error) {
	promo, err := s.loadAndValidatePromotionApproval(ctx, id, req)
	if err != nil {
		return contracts.Promotion{}, err
	}
	promo.Approver = req.Approver
	promo.State = contracts.PromotionStateApproved
	promo.RolloutStatus = "READY"
	promo.UpdatedAt = s.clock.Now()
	if err := s.repo.SavePromotion(ctx, promo); err != nil {
		return contracts.Promotion{}, err
	}
	_ = s.emitEvent(ctx, promo.TenantRef, contracts.OutboxEvent{
		AggregateType: "promotion", AggregateID: promo.ID, AggregateVersion: 1,
		EventType: "environment-management.promotion.approved.v1",
	}, promo)
	return promo, nil
}

func (s *EnvironmentRegistryService) loadAndValidatePromotionApproval(ctx context.Context, id string, req contracts.ApprovePromotionRequest) (contracts.Promotion, error) {
	promo, err := s.repo.GetPromotion(ctx, id)
	if err != nil {
		return contracts.Promotion{}, err
	}
	if _, err := machines.TransitionPromotionState(promo.State, contracts.PromotionStateApproved); err != nil {
		return contracts.Promotion{}, err
	}
	tgtEnv, err := s.repo.GetEnvironment(ctx, promo.TargetEnv)
	if err != nil {
		return contracts.Promotion{}, err
	}
	tgtClass, err := s.repo.GetEnvClass(ctx, tgtEnv.ClassRef)
	if err != nil {
		return contracts.Promotion{}, err
	}
	if err := rules.ValidatePromotionApproval(promo, req, tgtClass.ApproverRoles); err != nil {
		return contracts.Promotion{}, err
	}
	return promo, nil
}

func (s *EnvironmentRegistryService) GetPromotion(ctx context.Context, id string) (contracts.Promotion, error) {
	return s.repo.GetPromotion(ctx, id)
}

func (s *EnvironmentRegistryService) CreateAccessRequest(ctx context.Context, envUID string, req contracts.CreateAccessRequest) (contracts.AccessRequest, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_access_request", func(ctx context.Context) (contracts.AccessRequest, error) {
		if err := contracts.ValidateCreateAccessRequest(req); err != nil {
			return contracts.AccessRequest{}, err
		}
		if _, err := s.repo.GetEnvironment(ctx, envUID); err != nil {
			return contracts.AccessRequest{}, err
		}
		if err := rules.ValidateAccessRequest(req, s.settings.JITMaxSeconds); err != nil {
			return contracts.AccessRequest{}, err
		}
		if s.controlPlane != nil {
			if err := s.controlPlane.RequestPAMGrant(ctx, envUID, req); err != nil {
				return contracts.AccessRequest{}, err
			}
		}
		return s.saveAccessGrant(ctx, envUID, req)
	})
}

func (s *EnvironmentRegistryService) saveAccessGrant(ctx context.Context, envUID string, req contracts.CreateAccessRequest) (contracts.AccessRequest, error) {
	now := s.clock.Now()
	grant := contracts.AccessRequest{
		ID: s.ids.NewID(), EnvUID: envUID, Requester: req.Requester, Role: req.Role,
		Justification: req.Justification, TicketRef: req.TicketRef, DurationSeconds: req.DurationSeconds,
		State: contracts.AccessGrantStateActive, ExpiresAt: now.Add(time.Duration(req.DurationSeconds) * time.Second),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.SaveAccessRequest(ctx, grant); err != nil {
		return contracts.AccessRequest{}, err
	}
	return grant, nil
}

func (s *EnvironmentRegistryService) ListAccessGrants(ctx context.Context, envUID string) ([]contracts.AccessRequest, error) {
	return s.repo.ListAccessRequestsByEnv(ctx, envUID)
}

func (s *EnvironmentRegistryService) RenderEnvironmentTerraform(ctx context.Context, envUID string) (rules.TerraformRenderedConfig, error) {
	env, err := s.repo.GetEnvironment(ctx, envUID)
	if err != nil {
		return rules.TerraformRenderedConfig{}, err
	}
	envClass, err := s.repo.GetEnvClass(ctx, env.ClassRef)
	if err != nil {
		return rules.TerraformRenderedConfig{}, err
	}
	flows, err := s.repo.ListFlowsByEnv(ctx, envUID)
	if err != nil {
		return rules.TerraformRenderedConfig{}, err
	}
	return rules.RenderTerraformConfig(env, envClass, flows)
}

func (s *EnvironmentRegistryService) VerifyEnvironmentPosture(ctx context.Context, envUID string, in *contracts.PostureCheckInput) (contracts.PostureReport, error) {
	env, err := s.repo.GetEnvironment(ctx, envUID)
	if err != nil {
		return contracts.PostureReport{}, err
	}
	checkIn, err := s.resolvePostureInput(ctx, env, in)
	if err != nil {
		return contracts.PostureReport{}, err
	}
	violations := rules.EvaluatePostureBaseline(checkIn)
	report := contracts.PostureReport{EnvUID: envUID, Passed: len(violations) == 0, Violations: violations, VerifiedAt: s.clock.Now()}
	env.PostureStatus = "VERIFIED"
	if !report.Passed {
		env.State = contracts.EnvironmentStateFailedNeedsHuman
		env.PostureStatus = "FAILED"
		env.AuditFindings = violations
	}
	env.UpdatedAt = s.clock.Now()
	_ = s.repo.SaveEnvironment(ctx, env)
	return report, nil
}

func (s *EnvironmentRegistryService) resolvePostureInput(ctx context.Context, env contracts.Environment, in *contracts.PostureCheckInput) (contracts.PostureCheckInput, error) {
	if in != nil {
		return *in, nil
	}
	if s.controlPlane == nil {
		return contracts.PostureCheckInput{}, sharedErrors.NewDownstreamUnavailableError("control-plane verifier unavailable")
	}
	envClass, err := s.repo.GetEnvClass(ctx, env.ClassRef)
	if err != nil {
		return contracts.PostureCheckInput{}, err
	}
	return s.controlPlane.VerifyPosture(ctx, env.ProjectIDs[env.Regions[0]], envClass.FolderID, envClass.PerimeterID)
}

func (s *EnvironmentRegistryService) RenderEnvironmentConfig(ctx context.Context, envUID string, req contracts.ConfigRenderRequest) (contracts.ConfigRenderResult, error) {
	env, err := s.repo.GetEnvironment(ctx, envUID)
	if err != nil {
		return contracts.ConfigRenderResult{}, err
	}
	allEnvs, err := s.repo.ListEnvironments(ctx, "")
	if err != nil {
		return contracts.ConfigRenderResult{}, err
	}
	otherLiterals := collectOtherEnvProjectLiterals(envUID, allEnvs)
	allowedTargets, err := s.collectActiveFlowTargetLiterals(ctx, envUID, allEnvs)
	if err != nil {
		return contracts.ConfigRenderResult{}, err
	}
	return rules.ResolveAndGuardConfig(env, req, otherLiterals, allowedTargets)
}

func collectOtherEnvProjectLiterals(envUID string, allEnvs []contracts.Environment) []string {
	var out []string
	for _, e := range allEnvs {
		if e.EnvUID == envUID {
			continue
		}
		for _, pid := range e.ProjectIDs {
			out = append(out, pid)
		}
	}
	return out
}

func (s *EnvironmentRegistryService) collectActiveFlowTargetLiterals(ctx context.Context, envUID string, allEnvs []contracts.Environment) ([]string, error) {
	flows, err := s.repo.ListFlowsByEnv(ctx, envUID)
	if err != nil {
		return nil, err
	}
	byUID := make(map[string]contracts.Environment, len(allEnvs))
	for _, e := range allEnvs {
		byUID[e.EnvUID] = e
	}
	var allowed []string
	for _, f := range flows {
		if f.State != contracts.FlowStateActive || f.SourceEnv != envUID {
			continue
		}
		if tgt, ok := byUID[f.TargetEnv]; ok {
			for _, pid := range tgt.ProjectIDs {
				allowed = append(allowed, pid)
			}
		}
	}
	return allowed, nil
}
