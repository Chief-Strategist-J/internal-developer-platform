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
	"errors"
	"fmt"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/machines"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/domain/workflows"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type EnvironmentRegistryService struct {
	edge          ports.EdgeSettingsStore
	repo          ports.EnvironmentRegistryRepositoryPort
	controlPlane  ports.ControlPlanePort
	billing       ports.TenantBillingPort
	attestation   ports.ArtifactAttestationPort
	clock         ports.ClockPort
	ids           ports.IDGeneratorPort
	settings      contracts.RegistrySettings
	appEnvRepo    ports.AppEnvRepositoryPort
	appEnvSecrets ports.AppEnvSecretsPort
	envAppLookup  ports.EnvAppLookupPort
	appEnvParams  contracts.AppEnvParams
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

func (s *EnvironmentRegistryService) SetBillingPort(billing ports.TenantBillingPort) {
	s.billing = billing
}

func (s *EnvironmentRegistryService) SetAttestationPort(att ports.ArtifactAttestationPort) {
	s.attestation = att
}

func (s *EnvironmentRegistryService) UpsertEnvClass(ctx context.Context, c contracts.EnvironmentClass) (contracts.EnvironmentClass, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"upsert_env_class", func(ctx context.Context) (contracts.EnvironmentClass, error) {
		return s.upsertEnvClass(ctx, c)
	})
}

func (s *EnvironmentRegistryService) upsertEnvClass(ctx context.Context, c contracts.EnvironmentClass) (contracts.EnvironmentClass, error) {
	if err := traceRule(ctx, contracts.SpanSchemaPrefix+"upsert_env_class", func() error { return contracts.ValidateUpsertEnvClass(c) }); err != nil {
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
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_env_classes", func(ctx context.Context) ([]contracts.EnvironmentClass, error) {
		return s.listEnvClasses(ctx)
	})
}

func (s *EnvironmentRegistryService) listEnvClasses(ctx context.Context) ([]contracts.EnvironmentClass, error) {
	return s.repo.ListEnvClasses(ctx)
}

func (s *EnvironmentRegistryService) UpsertEnvType(ctx context.Context, t contracts.EnvironmentType) (contracts.EnvironmentType, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"upsert_env_type", func(ctx context.Context) (contracts.EnvironmentType, error) {
		return s.upsertEnvType(ctx, t)
	})
}

func (s *EnvironmentRegistryService) upsertEnvType(ctx context.Context, t contracts.EnvironmentType) (contracts.EnvironmentType, error) {
	if err := traceRule(ctx, contracts.SpanSchemaPrefix+"upsert_env_type", func() error { return contracts.ValidateUpsertEnvType(t) }); err != nil {
		return contracts.EnvironmentType{}, err
	}
	if _, err := s.repo.GetEnvClass(ctx, t.ClassRef); err != nil {
		return contracts.EnvironmentType{}, sharedErrors.NewValidationError("invalid class_ref: " + err.Error()).At("class_ref")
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
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_env_types", func(ctx context.Context) ([]contracts.EnvironmentType, error) {
		return s.listEnvTypes(ctx)
	})
}

func (s *EnvironmentRegistryService) listEnvTypes(ctx context.Context) ([]contracts.EnvironmentType, error) {
	return s.repo.ListEnvTypes(ctx)
}

func (s *EnvironmentRegistryService) PlanEnvironment(ctx context.Context, req contracts.CreateEnvironmentRequest) (contracts.EnvironmentPlan, error) {
	return instrument.SpanResult(ctx, "environment-management.service.plan", func(ctx context.Context) (contracts.EnvironmentPlan, error) {
		if err := traceRule(ctx, contracts.SpanSchemaPrefix+"create_environment_request", func() error { return contracts.ValidateCreateEnvironmentRequest(req) }); err != nil {
			return contracts.EnvironmentPlan{}, err
		}
		envType, envClass, err := s.resolveTypeAndClass(ctx, req.TypeRef)
		if err != nil {
			return contracts.EnvironmentPlan{}, err
		}
		if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_regions_subset", func() error { return rules.ValidateRegionsSubset(req.Regions, envClass.AllowedRegions) }); err != nil {
			return contracts.EnvironmentPlan{}, err
		}
		if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_data_classes_for_regions", func() error { return rules.ValidateDataClassesForRegions(req.DataClasses, req.Regions) }); err != nil {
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
		state, findings, err := s.evaluateInitialEnvState(ctx, req, plan)
		if err != nil {
			return contracts.Environment{}, err
		}
		env := s.buildNewEnvironment(req, plan, state, findings)
		if err := s.applyCreateBillingAccount(ctx, &env); err != nil {
			return contracts.Environment{}, err
		}
		if err := s.persistEnvAndAllocateCIDRs(ctx, &env); err != nil {
			return contracts.Environment{}, err
		}
		return s.finalizeProvisionAndLedger(ctx, env)
	})
}

func (s *EnvironmentRegistryService) persistEnvAndAllocateCIDRs(ctx context.Context, env *contracts.Environment) error {
	envClass, err := s.repo.GetEnvClass(ctx, env.ClassRef)
	if err != nil {
		return err
	}
	quotaLimit := envClass.MaxQuotaPerTenant
	if quotaLimit <= 0 {
		quotaLimit = s.settings.TenantDefaultQuota
	}
	if err := s.repo.CreateEnvironmentWithQuota(ctx, *env, quotaLimit); err != nil {
		return err
	}
	if err := s.allocateEnvRegionCIDRs(ctx, env); err != nil {
		return err
	}
	return s.repo.SaveEnvironment(ctx, *env)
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
	if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_tenant_quota", func() error {
		return rules.ValidateTenantQuota(activeCount, envClass.MaxQuotaPerTenant, s.settings.TenantDefaultQuota)
	}); err != nil {
		return sharedErrors.NewConflictError(err.Error())
	}
	if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_requester_allowed", func() error { return rules.ValidateRequesterAllowed(req.RequesterRoles, envClass.ApproverRoles) }); err != nil {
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

func (s *EnvironmentRegistryService) resolveExpectedBilling(ctx context.Context, tenantRef string) (string, string) {
	if s.billing == nil {
		return "", ""
	}
	acct, err := instrument.SpanResult(ctx, contracts.SpanPortPrefix+"billing", func(ctx context.Context) (string, error) {
		return s.billing.ResolveTenantBillingAccount(ctx, tenantRef)
	})
	if err != nil {
		return "", "tenant_billing_lookup_failed:" + err.Error()
	}
	acct = strings.TrimSpace(acct)
	if acct == "" {
		return "", "tenant_billing_account_missing"
	}
	return acct, ""
}

func (s *EnvironmentRegistryService) applyCreateBillingAccount(ctx context.Context, env *contracts.Environment) error {
	if s.billing == nil || env.Mode != contracts.EnvironmentModeCreate {
		return nil
	}
	acct, reason := s.resolveExpectedBilling(ctx, env.TenantRef)
	if reason != "" {
		return fmt.Errorf("%w: %s", rules.ErrBillingAccountRequired, reason)
	}
	env.BillingAccount = acct
	return nil
}

func (s *EnvironmentRegistryService) resolveAdoptionAudit(ctx context.Context, req contracts.CreateEnvironmentRequest, plan contracts.EnvironmentPlan, expectedFolder, expectedBilling string) (*contracts.AdoptionAuditInput, []string) {
	auditIn := req.AdoptionAudit
	if auditIn == nil && s.controlPlane != nil && len(plan.Regions) > 0 {
		fetched, aErr := s.controlPlane.AuditProject(ctx, plan.ProjectIDs[plan.Regions[0]], expectedFolder, expectedBilling)
		if aErr != nil {
			return nil, []string{"adoption_audit_failed:" + aErr.Error()}
		}
		auditIn = &fetched
	}
	if auditIn != nil && expectedBilling != "" && strings.TrimSpace(auditIn.ExpectedBillingID) == "" {
		auditIn.ExpectedBillingID = expectedBilling
	}
	return auditIn, nil
}

func (s *EnvironmentRegistryService) evaluateInitialEnvState(ctx context.Context, req contracts.CreateEnvironmentRequest, plan contracts.EnvironmentPlan) (contracts.EnvironmentState, []string, error) {
	if req.Mode != contracts.EnvironmentModeAdopt {
		return contracts.EnvironmentStateProvisioning, nil, nil
	}
	envClass, err := s.repo.GetEnvClass(ctx, plan.ClassRef)
	if err != nil {
		return "", nil, err
	}
	expectedBilling, billErrReason := s.resolveExpectedBilling(ctx, req.TenantRef)
	if billErrReason != "" {
		return contracts.EnvironmentStateAdoptionBlocked, []string{billErrReason}, nil
	}
	auditIn, blocked := s.resolveAdoptionAudit(ctx, req, plan, envClass.FolderID, expectedBilling)
	if len(blocked) > 0 {
		return contracts.EnvironmentStateAdoptionBlocked, blocked, nil
	}
	if auditIn == nil {
		return contracts.EnvironmentStateAdopting, []string{"quarantine_audit_pending"}, nil
	}
	findings, err := traceDecision(ctx, "evaluate_adoption_audit", func() ([]string, error) { return rules.EvaluateAdoptionAudit(*auditIn, envClass.FolderID) })
	if err != nil {
		return "", nil, sharedErrors.NewConflictError(err.Error())
	}
	if len(findings) > 0 {
		return contracts.EnvironmentStateAdoptionBlocked, findings, nil
	}
	return contracts.EnvironmentStateProvisioning, nil, nil
}

func (s *EnvironmentRegistryService) finalizeProvisionAndLedger(ctx context.Context, env contracts.Environment) (contracts.Environment, error) {
	steps := workflows.BuildStaticProvisionWorkflowSteps(env.Mode)
	firstStep, lastStep := steps[0].ID, steps[len(steps)-1].ID
	op := s.newOperationEntry(env, "", firstStep, string(env.State))
	if err := s.repo.SaveOperation(ctx, op); err != nil {
		return env, err
	}
	if env.State != contracts.EnvironmentStateProvisioning || s.controlPlane == nil {
		return env, nil
	}
	return s.completeProvisioningLifecycle(ctx, env, op, lastStep)
}

func (s *EnvironmentRegistryService) completeProvisioningLifecycle(ctx context.Context, env contracts.Environment, op contracts.OperationLedgerEntry, lastStep string) (contracts.Environment, error) {
	prURL, ok := s.provisionWithControlPlane(ctx, &env, &op)
	op.ExternalOpName, op.Step, op.UpdatedAt = prURL, lastStep, s.clock.Now()
	if !ok {
		return s.failProvisioningLifecycle(ctx, env, op, "")
	}
	if errMsg, failed := s.verifyPostureOrFail(ctx, &env); failed {
		return s.failProvisioningLifecycle(ctx, env, op, errMsg)
	}
	op.Status = string(env.State)
	if err := s.saveOperationAndOutbox(ctx, env, op); err != nil {
		return env, err
	}
	return env, nil
}

func (s *EnvironmentRegistryService) verifyPostureOrFail(ctx context.Context, env *contracts.Environment) (string, bool) {
	rep, vErr := s.VerifyEnvironmentPosture(ctx, env.EnvUID, nil)
	if refreshed, gErr := s.repo.GetEnvironment(ctx, env.EnvUID); gErr == nil {
		*env = refreshed
	}
	if vErr == nil && rep.Passed {
		return "", false
	}
	if vErr != nil {
		env.AuditFindings = append(env.AuditFindings, "posture_verify:"+vErr.Error())
		return vErr.Error(), true
	}
	return "", true
}

func (s *EnvironmentRegistryService) saveOperationAndOutbox(ctx context.Context, env contracts.Environment, op contracts.OperationLedgerEntry) error {
	if env.State != contracts.EnvironmentStateReady {
		return s.repo.SaveOperation(ctx, op)
	}
	ev, err := buildOutboxEvent(ctx, s, env.TenantRef, contracts.OutboxEvent{
		AggregateType: "environment", AggregateID: env.EnvUID, AggregateVersion: int64(env.Version),
		EventType: "environment-management.environment.provisioned.v1",
	}, env)
	if err != nil {
		return err
	}
	if w, ok := s.repo.(atomicRegistryOutboxWriter); ok {
		return w.SaveOperationWithOutbox(ctx, op, ev)
	}
	if err := s.repo.SaveOperation(ctx, op); err != nil {
		return err
	}
	return s.repo.AppendOutbox(ctx, ev)
}

func (s *EnvironmentRegistryService) failProvisioningLifecycle(ctx context.Context, env contracts.Environment, op contracts.OperationLedgerEntry, errMsg string) (contracts.Environment, error) {
	env.State = contracts.EnvironmentStateFailedNeedsHuman
	env.UpdatedAt = s.clock.Now()
	if err := s.repo.SaveEnvironment(ctx, env); err != nil {
		return env, err
	}
	op.Status = string(env.State)
	op.ErrorMessage = errMsg
	op.UpdatedAt = s.clock.Now()
	if err := s.repo.SaveOperation(ctx, op); err != nil {
		return env, err
	}
	return env, nil
}

func (s *EnvironmentRegistryService) provisionWithControlPlane(ctx context.Context, env *contracts.Environment, op *contracts.OperationLedgerEntry) (string, bool) {
	if err := s.provisionRegionalInfra(ctx, env, env.Regions); err != nil {
		return s.markProvisionFail(env, "kms_gke:"+err.Error(), "")
	}
	if err := s.repo.SaveEnvironment(ctx, *env); err != nil {
		recovered(ctx, "save_environment_failed", err)
	}
	mainHCL, err := s.renderPRMainHCL(ctx, env.EnvUID)
	if err != nil {
		return s.markProvisionFail(env, "terraform_render:"+err.Error(), "")
	}
	prURL, err := s.controlPlane.CommitTerraformAndOpenPR(ctx, env.TerraformStack, "feat/"+env.EnvUID, mainHCL)
	if err != nil {
		return s.markProvisionFail(env, "git_pr:"+err.Error(), "")
	}
	if err := s.executeProvisionStepsWithPlan(ctx, env, op, workflows.BuildStaticProvisionWorkflowSteps(env.Mode)); err != nil {
		return s.markProvisionFail(env, "workflow:"+err.Error(), prURL)
	}
	if err := s.repo.SaveEnvironment(ctx, *env); err != nil {
		recovered(ctx, "save_environment_failed", err)
	}
	return prURL, true
}

func (s *EnvironmentRegistryService) markProvisionFail(env *contracts.Environment, finding, prURL string) (string, bool) {
	env.State = contracts.EnvironmentStateFailedNeedsHuman
	env.AuditFindings = append(env.AuditFindings, finding)
	return prURL, false
}

func (s *EnvironmentRegistryService) renderPRMainHCL(ctx context.Context, envUID string) (string, error) {
	tfCfg, err := s.RenderEnvironmentTerraform(ctx, envUID)
	if err != nil {
		return "", err
	}
	return rules.RenderTerraformMainHCL(tfCfg)
}

func (s *EnvironmentRegistryService) executeProvisionStepsWithPlan(ctx context.Context, env *contracts.Environment, op *contracts.OperationLedgerEntry, steps []workflows.Step) error {
	for _, st := range steps {
		switch st.ID {
		case "terraform_plan":
			planHash, err := s.controlPlane.ExecuteTerraformPlanStep(ctx, env.EnvUID, string(env.Mode))
			if err != nil {
				return err
			}
			op.PlanHash, op.Step, op.UpdatedAt = planHash, st.ID, s.clock.Now()
			if err := s.repo.SaveOperation(ctx, *op); err != nil {
				recovered(ctx, "save_operation_failed", err)
			}
		case "terraform_apply":
			if strings.TrimSpace(op.PlanHash) == "" {
				return sharedErrors.NewConflictError("saved tfplan.binary plan_hash missing prior to apply")
			}
			if err := s.controlPlane.ExecuteStepWithPlan(ctx, env.EnvUID, st.ID, op.PlanHash); err != nil {
				return err
			}
		default:
			if err := s.controlPlane.ExecuteStep(ctx, env.EnvUID, st.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *EnvironmentRegistryService) provisionRegionalInfra(ctx context.Context, env *contracts.Environment, regions []string) error {
	if s.controlPlane == nil {
		return nil
	}
	if env.KMSKeys == nil {
		env.KMSKeys = make(map[string]string, len(regions))
	}
	for _, r := range regions {
		pid := env.ProjectIDs[r]
		if pid == "" {
			continue
		}
		key, err := s.controlPlane.EnsureRegionalKMSAndCluster(ctx, pid, r, env.EnvUID, env.SubnetCIDRs[r])
		if err != nil {
			return err
		}
		if key != "" {
			env.KMSKeys[r] = key
		}
	}
	return nil
}

func (s *EnvironmentRegistryService) allocateEnvRegionCIDRs(ctx context.Context, env *contracts.Environment) error {
	if env.SubnetCIDRs == nil {
		env.SubnetCIDRs = make(map[string]string, len(env.Regions))
	}
	for _, r := range env.Regions {
		if env.SubnetCIDRs[r] != "" {
			continue
		}
		cidr, err := s.repo.AllocateRegionCIDR(ctx, env.TenantRef, env.ClassRef, r, env.EnvUID)
		if err != nil {
			return err
		}
		env.SubnetCIDRs[r] = cidr
	}
	return nil
}

func (s *EnvironmentRegistryService) executeWorkflowSteps(ctx context.Context, targetID string, steps []workflows.Step) error {
	if s.controlPlane == nil {
		return nil
	}
	for _, st := range steps {
		if err := s.controlPlane.ExecuteStep(ctx, targetID, st.ID); err != nil {
			return err
		}
	}
	return nil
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

func (s *EnvironmentRegistryService) newOperationEntry(env contracts.Environment, extOp, step, status string) contracts.OperationLedgerEntry {
	now := s.clock.Now()
	return contracts.OperationLedgerEntry{
		ID: s.ids.NewID(), EnvUID: env.EnvUID, TenantRef: env.TenantRef,
		IdempotencyKey: "env-create:" + env.EnvUID, OperationType: string(env.Mode),
		ExternalOpName: extOp, Step: step, Status: status, CreatedAt: now, UpdatedAt: now,
	}
}

type atomicRegistryOutboxWriter interface {
	SaveOperationWithOutbox(ctx context.Context, op contracts.OperationLedgerEntry, ev contracts.OutboxEvent) error
	SaveEnvironmentWithOutbox(ctx context.Context, env contracts.Environment, ev contracts.OutboxEvent) error
	SaveFlowWithOutbox(ctx context.Context, flow contracts.CrossEnvFlow, ev contracts.OutboxEvent) error
	SavePromotionWithOutbox(ctx context.Context, promo contracts.Promotion, ev contracts.OutboxEvent) error
}

func buildOutboxEvent[T any](ctx context.Context, s *EnvironmentRegistryService, tenant string, ev contracts.OutboxEvent, payload T) (contracts.OutboxEvent, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return contracts.OutboxEvent{}, err
	}
	ev.ID = s.ids.NewID()
	ev.SchemaVersion = "v1"
	ev.Payload = string(raw)
	ev.Headers = map[string]string{"tenant_id": tenant}
	ev.OccurredAt = s.clock.Now()
	instrument.InjectMap(ctx, ev.Headers)
	return ev, nil
}

func (s *EnvironmentRegistryService) saveEnvAndOutbox(ctx context.Context, env contracts.Environment, ev contracts.OutboxEvent) error {
	built, err := buildOutboxEvent(ctx, s, env.TenantRef, ev, env)
	if err != nil {
		return err
	}
	if w, ok := s.repo.(atomicRegistryOutboxWriter); ok {
		return w.SaveEnvironmentWithOutbox(ctx, env, built)
	}
	if err := s.repo.SaveEnvironment(ctx, env); err != nil {
		return err
	}
	return s.repo.AppendOutbox(ctx, built)
}

func (s *EnvironmentRegistryService) saveFlowAndOutbox(ctx context.Context, flow contracts.CrossEnvFlow, ev contracts.OutboxEvent) error {
	built, err := buildOutboxEvent(ctx, s, flow.TenantRef, ev, flow)
	if err != nil {
		return err
	}
	if w, ok := s.repo.(atomicRegistryOutboxWriter); ok {
		return w.SaveFlowWithOutbox(ctx, flow, built)
	}
	if err := s.repo.SaveFlow(ctx, flow); err != nil {
		return err
	}
	return s.repo.AppendOutbox(ctx, built)
}

func (s *EnvironmentRegistryService) savePromoAndOutbox(ctx context.Context, promo contracts.Promotion, ev contracts.OutboxEvent) error {
	built, err := buildOutboxEvent(ctx, s, promo.TenantRef, ev, promo)
	if err != nil {
		return err
	}
	if w, ok := s.repo.(atomicRegistryOutboxWriter); ok {
		return w.SavePromotionWithOutbox(ctx, promo, built)
	}
	if err := s.repo.SavePromotion(ctx, promo); err != nil {
		return err
	}
	return s.repo.AppendOutbox(ctx, built)
}

func (s *EnvironmentRegistryService) emitEvent(ctx context.Context, tenant string, ev contracts.OutboxEvent, rawPayload []byte) error {
	ev.ID = s.ids.NewID()
	ev.SchemaVersion = "v1"
	ev.Payload = string(rawPayload)
	ev.Headers = map[string]string{"tenant_id": tenant}
	ev.OccurredAt = s.clock.Now()
	instrument.InjectMap(ctx, ev.Headers)
	return s.repo.AppendOutbox(ctx, ev)
}

func emitTypedRegistryEvent[T any](ctx context.Context, s *EnvironmentRegistryService, tenant string, ev contracts.OutboxEvent, payload T) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return s.emitEvent(ctx, tenant, ev, raw)
}

func (s *EnvironmentRegistryService) GetEnvironment(ctx context.Context, envUID string) (contracts.Environment, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_environment", func(ctx context.Context) (contracts.Environment, error) {
		return s.getEnvironment(ctx, envUID)
	})
}

func (s *EnvironmentRegistryService) getEnvironment(ctx context.Context, envUID string) (contracts.Environment, error) {
	return s.repo.GetEnvironment(ctx, envUID)
}

func (s *EnvironmentRegistryService) ListEnvironments(ctx context.Context, tenantRef string) ([]contracts.Environment, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_environments", func(ctx context.Context) ([]contracts.Environment, error) {
		return s.listEnvironments(ctx, tenantRef)
	})
}

func (s *EnvironmentRegistryService) listEnvironments(ctx context.Context, tenantRef string) ([]contracts.Environment, error) {
	return s.repo.ListEnvironments(ctx, tenantRef)
}

func (s *EnvironmentRegistryService) UpdateEnvironment(ctx context.Context, envUID string, req contracts.UpdateEnvironmentRequest) (contracts.Environment, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"update_environment", func(ctx context.Context) (contracts.Environment, error) {
		return s.updateEnvironment(ctx, envUID, req)
	})
}

func (s *EnvironmentRegistryService) updateEnvironment(ctx context.Context, envUID string, req contracts.UpdateEnvironmentRequest) (contracts.Environment, error) {
	env, envClass, err := s.loadUpdatableEnvAndClass(ctx, envUID, req)
	if err != nil {
		return contracts.Environment{}, err
	}
	if err := s.applyRegionAdditions(ctx, &env, envClass, req.AddRegions); err != nil {
		return contracts.Environment{}, err
	}
	if len(req.DataClasses) > 0 {
		env.DataClasses = req.DataClasses
	}
	expectedVersion := env.Version
	env.Version++
	env.UpdatedAt = s.clock.Now()
	if err := s.repo.UpdateEnvironmentVersioned(ctx, env, expectedVersion); err != nil {
		return contracts.Environment{}, err
	}
	if err := s.syncUpdatedEnvironmentInfra(ctx, &env, req.AddRegions); err != nil {
		return contracts.Environment{}, err
	}
	return env, nil
}

func (s *EnvironmentRegistryService) loadUpdatableEnvAndClass(ctx context.Context, envUID string, req contracts.UpdateEnvironmentRequest) (contracts.Environment, contracts.EnvironmentClass, error) {
	env, err := s.repo.GetEnvironment(ctx, envUID)
	if err != nil {
		return contracts.Environment{}, contracts.EnvironmentClass{}, err
	}
	if env.State == contracts.EnvironmentStateRetired || env.State == contracts.EnvironmentStateRetiring {
		return contracts.Environment{}, contracts.EnvironmentClass{}, sharedErrors.NewConflictError("cannot update retiring or retired environment")
	}
	envClass, err := s.repo.GetEnvClass(ctx, env.ClassRef)
	if err != nil {
		return contracts.Environment{}, contracts.EnvironmentClass{}, err
	}
	err = traceRule(ctx, contracts.SpanRulesPrefix+"validate_data_classes_for_regions", func() error {
		return rules.ValidateDataClassesForRegions(effectiveDataClasses(env.DataClasses, req.DataClasses), append(append([]string(nil), env.Regions...), req.AddRegions...))
	})
	return env, envClass, err
}

func effectiveDataClasses(existing, updated []string) []string {
	if len(updated) > 0 {
		return updated
	}
	return existing
}

func (s *EnvironmentRegistryService) syncUpdatedEnvironmentInfra(ctx context.Context, env *contracts.Environment, addedRegions []string) error {
	if s.controlPlane == nil {
		return nil
	}
	if len(addedRegions) > 0 {
		if err := s.provisionRegionalInfra(ctx, env, addedRegions); err != nil {
			return err
		}
		if err := s.repo.SaveEnvironment(ctx, *env); err != nil {
			recovered(ctx, "save_environment_failed", err)
		}
	}
	mainHCL, renderErr := s.renderPRMainHCL(ctx, env.EnvUID)
	if renderErr != nil {
		recovered(ctx, "patch_render_failed", renderErr)
	} else {
		if _, err := s.controlPlane.CommitTerraformAndOpenPR(ctx, env.TerraformStack, "patch/"+env.EnvUID, mainHCL); err != nil {
			recovered(ctx, "commit_terraform_failed", err)
		}
	}
	if len(addedRegions) > 0 {
		return s.executeWorkflowSteps(ctx, env.EnvUID, workflows.BuildAddRegionWorkflowSteps())
	}
	return nil
}

func (s *EnvironmentRegistryService) applyRegionAdditions(ctx context.Context, env *contracts.Environment, envClass contracts.EnvironmentClass, addRegions []string) error {
	if len(addRegions) == 0 {
		return nil
	}
	if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_regions_subset", func() error { return rules.ValidateRegionsSubset(addRegions, envClass.AllowedRegions) }); err != nil {
		return err
	}
	if env.SubnetCIDRs == nil {
		env.SubnetCIDRs = make(map[string]string, len(env.Regions)+len(addRegions))
	}
	for _, r := range addRegions {
		if _, exists := env.ProjectIDs[r]; exists {
			continue
		}
		pid, err := rules.GenerateOpaqueProjectID(envClass.Name)
		if err != nil {
			return err
		}
		cidr, err := s.repo.AllocateRegionCIDR(ctx, env.TenantRef, envClass.ID, r, env.EnvUID)
		if err != nil {
			return err
		}
		env.Regions = append(env.Regions, r)
		env.ProjectIDs[r] = pid
		env.SubnetCIDRs[r] = cidr
	}
	return nil
}

func (s *EnvironmentRegistryService) ReAuditEnvironment(ctx context.Context, envUID string, in *contracts.AdoptionAuditInput) (contracts.Environment, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"re_audit_environment", func(ctx context.Context) (contracts.Environment, error) {
		return s.reAuditEnvironment(ctx, envUID, in)
	})
}

func (s *EnvironmentRegistryService) reAuditEnvironment(ctx context.Context, envUID string, in *contracts.AdoptionAuditInput) (contracts.Environment, error) {
	env, err := s.repo.GetEnvironment(ctx, envUID)
	if err != nil {
		return contracts.Environment{}, err
	}
	if env.State != contracts.EnvironmentStateAdoptionBlocked && env.State != contracts.EnvironmentStateAdopting {
		return contracts.Environment{}, sharedErrors.NewConflictError("environment re-audit requires ADOPTION_BLOCKED or ADOPTING state")
	}
	return s.executeReAudit(ctx, env, in)
}

func (s *EnvironmentRegistryService) executeReAudit(ctx context.Context, env contracts.Environment, in *contracts.AdoptionAuditInput) (contracts.Environment, error) {
	env.State = contracts.EnvironmentStateAdopting
	env.UpdatedAt = s.clock.Now()
	if err := s.repo.SaveEnvironment(ctx, env); err != nil {
		recovered(ctx, "save_environment_failed", err)
	}
	req := contracts.CreateEnvironmentRequest{
		TenantRef: env.TenantRef, AppRef: env.AppRef, TypeRef: env.TypeRef,
		Mode: contracts.EnvironmentModeAdopt, Regions: env.Regions, AdoptionAudit: in,
	}
	plan := contracts.EnvironmentPlan{
		TenantRef: env.TenantRef, AppRef: env.AppRef, TypeRef: env.TypeRef, ClassRef: env.ClassRef,
		Regions: env.Regions, ProjectIDs: env.ProjectIDs,
	}
	nextState, findings, err := s.evaluateInitialEnvState(ctx, req, plan)
	if err != nil {
		return contracts.Environment{}, err
	}
	env.State, env.AuditFindings, env.Version, env.UpdatedAt = nextState, findings, env.Version+1, s.clock.Now()
	if err := s.repo.SaveEnvironment(ctx, env); err != nil {
		return contracts.Environment{}, err
	}
	return s.recordReAuditOperation(ctx, env)
}

func (s *EnvironmentRegistryService) recordReAuditOperation(ctx context.Context, env contracts.Environment) (contracts.Environment, error) {
	steps := workflows.BuildStaticProvisionWorkflowSteps(env.Mode)
	op := contracts.OperationLedgerEntry{
		ID: s.ids.NewID(), EnvUID: env.EnvUID, TenantRef: env.TenantRef,
		IdempotencyKey: fmt.Sprintf("env-reaudit:%s:v%d", env.EnvUID, env.Version),
		OperationType:  string(env.Mode), Step: steps[0].ID, Status: string(env.State),
		CreatedAt: env.UpdatedAt, UpdatedAt: env.UpdatedAt,
	}
	if err := s.repo.SaveOperation(ctx, op); err != nil {
		return env, err
	}
	if env.State != contracts.EnvironmentStateProvisioning || s.controlPlane == nil {
		return env, nil
	}
	return s.completeProvisioningLifecycle(ctx, env, op, steps[len(steps)-1].ID)
}

func (s *EnvironmentRegistryService) RetireEnvironment(ctx context.Context, envUID string, req ...contracts.RetireEnvironmentRequest) (contracts.Environment, error) {
	return instrument.SpanResult(ctx, "environment-management.service.retire", func(ctx context.Context) (contracts.Environment, error) {
		env, envClass, decision, err := s.loadRetireContext(ctx, envUID, req...)
		if err != nil {
			return contracts.Environment{}, err
		}
		if decision != "" {
			env.RetentionDecision = decision
		}
		now := s.clock.Now()
		for _, pid := range env.ProjectIDs {
			if err := s.repo.RetireProjectID(ctx, pid, now); err != nil {
				return contracts.Environment{}, err
			}
		}
		return s.finalizeRetirement(ctx, env, now, envClass)
	})
}

func (s *EnvironmentRegistryService) loadRetireContext(ctx context.Context, envUID string, req ...contracts.RetireEnvironmentRequest) (contracts.Environment, contracts.EnvironmentClass, string, error) {
	env, err := s.repo.GetEnvironment(ctx, envUID)
	if err != nil {
		return contracts.Environment{}, contracts.EnvironmentClass{}, "", err
	}
	if err := traceTransition(ctx, "transition_environment_state", string(env.State), string(contracts.EnvironmentStateRetiring), func() error {
		_, tErr := machines.TransitionEnvironmentState(env.State, contracts.EnvironmentStateRetiring)
		return tErr
	}); err != nil {
		return contracts.Environment{}, contracts.EnvironmentClass{}, "", err
	}
	envClass, err := s.repo.GetEnvClass(ctx, env.ClassRef)
	if err != nil {
		return contracts.Environment{}, contracts.EnvironmentClass{}, "", err
	}
	decision := env.RetentionDecision
	if len(req) > 0 && strings.TrimSpace(req[0].RetentionDecision) != "" {
		decision = strings.TrimSpace(req[0].RetentionDecision)
	}
	if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_retire_request", func() error { return rules.ValidateRetireRequest(envClass, decision) }); err != nil {
		return contracts.Environment{}, contracts.EnvironmentClass{}, "", err
	}
	return env, envClass, decision, nil
}

func (s *EnvironmentRegistryService) finalizeRetirement(ctx context.Context, env contracts.Environment, now time.Time, _ contracts.EnvironmentClass) (contracts.Environment, error) {
	if s.controlPlane != nil {
		if err := s.controlPlane.RetireEnvironmentResources(ctx, env); err != nil {
			return s.markRetireFailed(ctx, env, "retire_gcp:"+err.Error())
		}
	}
	if err := s.executeWorkflowSteps(ctx, env.EnvUID, workflows.BuildOrderedRetireWorkflowSteps()); err != nil {
		return s.markRetireFailed(ctx, env, "retire:"+err.Error())
	}
	env.State = contracts.EnvironmentStateRetired
	env.Version++
	env.UpdatedAt = now
	if err := s.saveEnvAndOutbox(ctx, env, contracts.OutboxEvent{
		AggregateType: "environment", AggregateID: env.EnvUID, AggregateVersion: int64(env.Version),
		EventType: "environment-management.environment.retired.v1",
	}); err != nil {
		return contracts.Environment{}, err
	}
	return env, nil
}

func (s *EnvironmentRegistryService) markRetireFailed(ctx context.Context, env contracts.Environment, finding string) (contracts.Environment, error) {
	env.State = contracts.EnvironmentStateFailedNeedsHuman
	env.AuditFindings = append(env.AuditFindings, finding)
	if err := s.repo.SaveEnvironment(ctx, env); err != nil {
		recovered(ctx, "save_environment_failed", err)
	}
	return contracts.Environment{}, sharedErrors.NewConflictError(finding)
}

func (s *EnvironmentRegistryService) CreatePreview(ctx context.Context, req contracts.CreatePreviewRequest) (contracts.EphemeralPreview, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_preview", func(ctx context.Context) (contracts.EphemeralPreview, error) {
		if err := traceRule(ctx, contracts.SpanSchemaPrefix+"create_preview_request", func() error { return contracts.ValidateCreatePreviewRequest(req) }); err != nil {
			return contracts.EphemeralPreview{}, err
		}
		if err := s.ensurePreviewNotTearingDown(ctx, req); err != nil {
			return contracts.EphemeralPreview{}, err
		}
		_, envClass, err := s.resolveTypeAndClass(ctx, req.TypeRef)
		if err != nil {
			return contracts.EphemeralPreview{}, err
		}
		clampedTTL, err := traceDecision(ctx, "clamp_preview_ttl", func() (int64, error) { return rules.ClampPreviewTTL(req.TTLSeconds, envClass.TTLMaxSeconds) })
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
	regions := envClass.AllowedRegions
	if len(regions) > 1 {
		regions = regions[:1]
	}
	env, err := s.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: req.TenantRef, AppRef: req.AppRef, TypeRef: req.TypeRef,
		Mode: contracts.EnvironmentModeCreate, Regions: regions,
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
	preview := s.buildPreviewRecord(req, env, ttl, reapAt, now)
	if err := s.repo.SavePreview(ctx, preview); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	return preview, nil
}

func (s *EnvironmentRegistryService) buildPreviewRecord(req contracts.CreatePreviewRequest, env contracts.Environment, ttl int64, reapAt, now time.Time) contracts.EphemeralPreview {
	return contracts.EphemeralPreview{
		ID: s.ids.NewID(), TenantRef: req.TenantRef, AppRef: req.AppRef, PRRef: req.PRRef,
		EnvUID: env.EnvUID, Namespace: "preview-" + req.PRRef, DNSRecord: req.PRRef + "." + req.AppRef + ".preview.internal",
		TTLSeconds: ttl, ReapAt: reapAt, State: env.State, CreatedAt: now, UpdatedAt: now,
	}
}

func (s *EnvironmentRegistryService) ExtendPreview(ctx context.Context, id string, req contracts.ExtendPreviewRequest) (contracts.EphemeralPreview, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"extend_preview", func(ctx context.Context) (contracts.EphemeralPreview, error) {
		return s.extendPreview(ctx, id, req)
	})
}

func (s *EnvironmentRegistryService) extendPreview(ctx context.Context, id string, req contracts.ExtendPreviewRequest) (contracts.EphemeralPreview, error) {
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
	nextReap, err := traceDecision(ctx, "validate_preview_extension", func() (time.Time, error) {
		return rules.ValidatePreviewExtension(preview, req.AdditionalSeconds, envClass.TTLMaxSeconds)
	})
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
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"delete_preview", func(ctx context.Context) (contracts.EphemeralPreview, error) {
		return s.deletePreview(ctx, id)
	})
}

func (s *EnvironmentRegistryService) deletePreview(ctx context.Context, id string) (contracts.EphemeralPreview, error) {
	preview, err := s.repo.GetPreview(ctx, id)
	if err != nil {
		return contracts.EphemeralPreview{}, err
	}
	prevState := preview.State
	if prevState != contracts.EnvironmentStateTearingDown {
		if preview, err = s.beginPreviewTeardown(ctx, preview); err != nil {
			return contracts.EphemeralPreview{}, err
		}
	}
	if err := s.teardownPreviewResources(ctx, preview, prevState); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	return s.finalizePreviewRetirement(ctx, preview, prevState)
}

func (s *EnvironmentRegistryService) beginPreviewTeardown(ctx context.Context, preview contracts.EphemeralPreview) (contracts.EphemeralPreview, error) {
	if err := traceTransition(ctx, "transition_environment_state", string(preview.State), string(contracts.EnvironmentStateTearingDown), func() error {
		_, tErr := machines.TransitionEnvironmentState(preview.State, contracts.EnvironmentStateTearingDown)
		return tErr
	}); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	preview.State = contracts.EnvironmentStateTearingDown
	preview.UpdatedAt = s.clock.Now()
	if err := s.repo.SavePreview(ctx, preview); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	return preview, nil
}

func (s *EnvironmentRegistryService) teardownPreviewResources(ctx context.Context, preview contracts.EphemeralPreview, prevState contracts.EnvironmentState) error {
	if s.controlPlane == nil {
		return nil
	}
	if err := s.controlPlane.CleanupPreviewEdgeResources(ctx, preview); err != nil && prevState != contracts.EnvironmentStateFailedNeedsHuman {
		return err
	}
	if err := s.executeWorkflowSteps(ctx, preview.ID, workflows.BuildPreviewTeardownWorkflowSteps()); err != nil && prevState != contracts.EnvironmentStateFailedNeedsHuman {
		return err
	}
	return nil
}

func (s *EnvironmentRegistryService) finalizePreviewRetirement(ctx context.Context, preview contracts.EphemeralPreview, prevState contracts.EnvironmentState) (contracts.EphemeralPreview, error) {
	if _, err := s.RetireEnvironment(ctx, preview.EnvUID, contracts.RetireEnvironmentRequest{RetentionDecision: "ephemeral_destroy"}); err != nil && prevState != contracts.EnvironmentStateFailedNeedsHuman {
		return contracts.EphemeralPreview{}, err
	}
	preview.State = contracts.EnvironmentStateRetired
	preview.UpdatedAt = s.clock.Now()
	if err := s.repo.SavePreview(ctx, preview); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	return preview, nil
}

func (s *EnvironmentRegistryService) CleanupOrphanPreviewEdge(ctx context.Context, previewID string) {
	if err := instrument.Span(ctx, contracts.SpanServicePrefix+"cleanup_orphan_preview_edge", func(ctx context.Context) error {
		return s.cleanupOrphanPreviewEdge(ctx, previewID)
	}); err != nil {
		recovered(ctx, "cleanup_orphan_preview_edge_failed", err)
	}
}

func (s *EnvironmentRegistryService) cleanupOrphanPreviewEdge(ctx context.Context, previewID string) error {
	if s.controlPlane == nil || strings.TrimSpace(previewID) == "" {
		return nil
	}
	preview, err := s.repo.GetPreview(ctx, previewID)
	if err != nil {
		return err
	}
	return s.controlPlane.CleanupPreviewEdgeResources(ctx, preview)
}

func (s *EnvironmentRegistryService) ReapExpiredPreviews(ctx context.Context, now time.Time) (int, error) {
	return instrument.SpanResult(ctx, "environment-management.service.reap_previews", func(ctx context.Context) (int, error) {
		expired, err := s.repo.ListExpiredPreviews(ctx, now)
		if err != nil {
			return 0, err
		}
		reaped := 0
		var firstErr error
		for _, p := range expired {
			if _, err := s.DeletePreview(ctx, p.ID); err != nil {
				instrument.Log(ctx, observability.LogLevelWarn, "preview reap failed; continuing with remaining previews", observability.String("preview_id", p.ID), observability.String("error", err.Error()))
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			if outErr := emitTypedRegistryEvent(ctx, s, p.TenantRef, contracts.OutboxEvent{
				AggregateType: "preview", AggregateID: p.ID, AggregateVersion: 1,
				EventType: "environment-management.preview.reaped.v1",
			}, p); outErr != nil && firstErr == nil {
				firstErr = outErr
			}
			reaped++
		}
		return reaped, firstErr
	})
}

func (s *EnvironmentRegistryService) CreateFlow(ctx context.Context, req contracts.CreateFlowRequest) (contracts.CrossEnvFlow, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_flow", func(ctx context.Context) (contracts.CrossEnvFlow, error) {
		if err := traceRule(ctx, contracts.SpanSchemaPrefix+"create_flow_request", func() error { return contracts.ValidateCreateFlowRequest(req) }); err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		srcClass, tgtClass, tenantRef, err := s.resolveFlowClasses(ctx, req.SourceEnv, req.TargetEnv)
		if err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_flow_creation", func() error { return rules.ValidateFlowCreation(srcClass.Name, tgtClass.Name, req) }); err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		flow := s.buildNewFlow(req, tenantRef)
		if err := s.repo.SaveFlow(ctx, flow); err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		return flow, nil
	})
}

func (s *EnvironmentRegistryService) resolveFlowClasses(ctx context.Context, srcUID, tgtUID string) (contracts.EnvironmentClass, contracts.EnvironmentClass, string, error) {
	srcEnv, err := s.repo.GetEnvironment(ctx, srcUID)
	if err != nil {
		return contracts.EnvironmentClass{}, contracts.EnvironmentClass{}, "", err
	}
	tgtEnv, err := s.repo.GetEnvironment(ctx, tgtUID)
	if err != nil {
		return contracts.EnvironmentClass{}, contracts.EnvironmentClass{}, "", err
	}
	if srcEnv.TenantRef == "" || srcEnv.TenantRef != tgtEnv.TenantRef {
		return contracts.EnvironmentClass{}, contracts.EnvironmentClass{}, "", sharedErrors.NewValidationError("flow environments must belong to one tenant")
	}
	srcClass, err := s.repo.GetEnvClass(ctx, srcEnv.ClassRef)
	if err != nil {
		return contracts.EnvironmentClass{}, contracts.EnvironmentClass{}, "", err
	}
	tgtClass, err := s.repo.GetEnvClass(ctx, tgtEnv.ClassRef)
	return srcClass, tgtClass, srcEnv.TenantRef, err
}

func (s *EnvironmentRegistryService) buildNewFlow(req contracts.CreateFlowRequest, tenantRef string) contracts.CrossEnvFlow {
	now := s.clock.Now()
	return contracts.CrossEnvFlow{
		ID: s.ids.NewID(), TenantRef: tenantRef, SourceEnv: req.SourceEnv, TargetEnv: req.TargetEnv, Kind: req.Kind,
		Services: append([]string{}, req.Services...), Methods: append([]string{}, req.Methods...), Identities: append([]string{}, req.Identities...), Direction: req.Direction,
		State: contracts.FlowStatePendingApproval, ExpiresAt: now.Add(time.Duration(req.TTLSeconds) * time.Second),
		CreatedAt: now, UpdatedAt: now,
	}
}

func (s *EnvironmentRegistryService) ApproveFlow(ctx context.Context, id string, req contracts.ApproveFlowRequest) (contracts.CrossEnvFlow, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"approve_flow", func(ctx context.Context) (contracts.CrossEnvFlow, error) {
		return s.approveFlow(ctx, id, req)
	})
}

func (s *EnvironmentRegistryService) approveFlow(ctx context.Context, id string, req contracts.ApproveFlowRequest) (contracts.CrossEnvFlow, error) {
	flow, err := s.repo.GetFlow(ctx, id)
	if err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	tgtClass, err := s.resolveFlowTargetClass(ctx, flow.TargetEnv)
	if err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	if s.settings.PerimeterSoakSeconds > 0 {
		return s.stageDryRunFlow(ctx, flow, req.Approver, tgtClass.PerimeterID)
	}
	if err := traceTransition(ctx, "transition_flow_state", string(flow.State), string(contracts.FlowStateActive), func() error {
		_, tErr := machines.TransitionFlowState(flow.State, contracts.FlowStateActive)
		return tErr
	}); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	if s.controlPlane != nil {
		if err := s.controlPlane.ApplyFlowControls(ctx, flow, tgtClass.PerimeterID); err != nil {
			return contracts.CrossEnvFlow{}, err
		}
	}
	return s.persistApprovedFlow(ctx, flow, req.Approver, tgtClass.PerimeterID)
}

func (s *EnvironmentRegistryService) resolveFlowTargetClass(ctx context.Context, targetEnvUID string) (contracts.EnvironmentClass, error) {
	tgtEnv, err := s.repo.GetEnvironment(ctx, targetEnvUID)
	if err != nil {
		return contracts.EnvironmentClass{}, err
	}
	return s.repo.GetEnvClass(ctx, tgtEnv.ClassRef)
}

func (s *EnvironmentRegistryService) stageDryRunFlow(ctx context.Context, flow contracts.CrossEnvFlow, approver, perimeterID string) (contracts.CrossEnvFlow, error) {
	if err := traceTransition(ctx, "transition_flow_state", string(flow.State), string(contracts.FlowStateDryRunSoak), func() error {
		_, tErr := machines.TransitionFlowState(flow.State, contracts.FlowStateDryRunSoak)
		return tErr
	}); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	if s.controlPlane != nil {
		if err := s.controlPlane.StageDryRunFlowControls(ctx, flow, perimeterID); err != nil {
			return contracts.CrossEnvFlow{}, err
		}
	}
	now := s.clock.Now()
	soakUntil := now.Add(time.Duration(s.settings.PerimeterSoakSeconds) * time.Second)
	flow.State = contracts.FlowStateDryRunSoak
	flow.DryRunStartedAt = &now
	flow.SoakUntil = &soakUntil
	flow.RenderedControls = rules.RenderFlowControls(flow, perimeterID)
	flow.Approver, flow.ApprovedAt, flow.UpdatedAt = approver, &now, now
	if err := s.repo.SaveFlow(ctx, flow); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	return flow, nil
}

func (s *EnvironmentRegistryService) PromoteSoakedFlows(ctx context.Context, now time.Time) (int, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"promote_soaked_flows", func(ctx context.Context) (int, error) {
		return s.promoteSoakedFlows(ctx, now)
	})
}

func (s *EnvironmentRegistryService) promoteSoakedFlows(ctx context.Context, now time.Time) (int, error) {
	ready, err := s.repo.ListDryRunFlowsReadyToPromote(ctx, now)
	if err != nil {
		return 0, err
	}
	promoted := 0
	for _, f := range ready {
		ok, pErr := s.evaluateAndPromoteFlow(ctx, f)
		if pErr != nil {
			return promoted, pErr
		}
		if ok {
			promoted++
		}
	}
	return promoted, nil
}

func (s *EnvironmentRegistryService) evaluateAndPromoteFlow(ctx context.Context, flow contracts.CrossEnvFlow) (bool, error) {
	tgtClass, err := s.resolveFlowTargetClass(ctx, flow.TargetEnv)
	if err != nil {
		return false, err
	}
	if s.controlPlane != nil {
		violated, vErr := s.controlPlane.CheckDryRunViolations(ctx, flow, tgtClass.PerimeterID)
		if vErr != nil {
			return false, vErr
		}
		if violated {
			_, rErr := s.teardownFlow(ctx, flow, contracts.FlowStateRevoked, "environment-management.flow.dry_run_violation_revoked.v1")
			return false, rErr
		}
		if err := s.controlPlane.ApplyFlowControls(ctx, flow, tgtClass.PerimeterID); err != nil {
			return false, err
		}
	}
	return s.commitPromotedFlow(ctx, flow, tgtClass.PerimeterID)
}

func (s *EnvironmentRegistryService) commitPromotedFlow(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) (bool, error) {
	if err := traceTransition(ctx, "transition_flow_state", string(flow.State), string(contracts.FlowStateActive), func() error {
		_, tErr := machines.TransitionFlowState(flow.State, contracts.FlowStateActive)
		return tErr
	}); err != nil {
		return false, err
	}
	flow.State = contracts.FlowStateActive
	flow.RenderedControls = rules.RenderFlowControls(flow, perimeterID)
	flow.UpdatedAt = s.clock.Now()
	if err := s.saveFlowAndOutbox(ctx, flow, contracts.OutboxEvent{
		AggregateType: "flow", AggregateID: flow.ID, AggregateVersion: 1, EventType: "environment-management.flow.promoted.v1",
	}); err != nil {
		return false, err
	}
	return true, nil
}

func (s *EnvironmentRegistryService) persistApprovedFlow(ctx context.Context, flow contracts.CrossEnvFlow, approver, perimeterID string) (contracts.CrossEnvFlow, error) {
	now := s.clock.Now()
	flow.State = contracts.FlowStateActive
	flow.RenderedControls = rules.RenderFlowControls(flow, perimeterID)
	flow.Approver = approver
	flow.ApprovedAt = &now
	flow.UpdatedAt = now
	if err := s.repo.SaveFlow(ctx, flow); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	return flow, nil
}

func (s *EnvironmentRegistryService) RevokeFlow(ctx context.Context, id string) (contracts.CrossEnvFlow, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"revoke_flow", func(ctx context.Context) (contracts.CrossEnvFlow, error) {
		return s.revokeFlow(ctx, id)
	})
}

func (s *EnvironmentRegistryService) revokeFlow(ctx context.Context, id string) (contracts.CrossEnvFlow, error) {
	flow, err := s.repo.GetFlow(ctx, id)
	if err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	if err := traceTransition(ctx, "transition_flow_state", string(flow.State), string(contracts.FlowStateRevoked), func() error {
		_, tErr := machines.TransitionFlowState(flow.State, contracts.FlowStateRevoked)
		return tErr
	}); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	return s.teardownFlow(ctx, flow, contracts.FlowStateRevoked, "environment-management.flow.revoked.v1")
}

func (s *EnvironmentRegistryService) teardownFlow(ctx context.Context, flow contracts.CrossEnvFlow, targetState contracts.FlowState, eventType string) (contracts.CrossEnvFlow, error) {
	if s.controlPlane != nil {
		if tgtEnv, err := s.repo.GetEnvironment(ctx, flow.TargetEnv); err == nil {
			if tgtCls, cErr := s.repo.GetEnvClass(ctx, tgtEnv.ClassRef); cErr == nil {
				if err := s.controlPlane.RevokeFlowControls(ctx, flow, tgtCls.PerimeterID); err != nil {
					return contracts.CrossEnvFlow{}, err
				}
			}
		}
	}
	flow.State = targetState
	flow.RenderedControls = nil
	flow.UpdatedAt = s.clock.Now()
	if err := s.saveFlowAndOutbox(ctx, flow, contracts.OutboxEvent{
		AggregateType: "flow", AggregateID: flow.ID, AggregateVersion: 1, EventType: eventType,
	}); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	return flow, nil
}

func (s *EnvironmentRegistryService) ExpireElapsedFlows(ctx context.Context, now time.Time) (int, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"expire_elapsed_flows", func(ctx context.Context) (int, error) {
		return s.expireElapsedFlows(ctx, now)
	})
}

func (s *EnvironmentRegistryService) expireElapsedFlows(ctx context.Context, now time.Time) (int, error) {
	active, err := s.repo.ListActiveFlows(ctx)
	if err != nil {
		return 0, err
	}
	expired := 0
	for _, f := range active {
		if f.ExpiresAt.After(now) {
			continue
		}
		if _, err := s.teardownFlow(ctx, f, contracts.FlowStateExpired, "environment-management.flow.expired.v1"); err != nil {
			return expired, err
		}
		expired++
	}
	return expired, nil
}

func (s *EnvironmentRegistryService) DetectExpiringFlows(ctx context.Context) (int, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"detect_expiring_flows", func(ctx context.Context) (int, error) {
		return s.detectExpiringFlows(ctx)
	})
}

func (s *EnvironmentRegistryService) detectExpiringFlows(ctx context.Context) (int, error) {
	cutoff := s.clock.Now().Add(time.Duration(s.settings.FlowWarnSeconds) * time.Second)
	flows, err := s.repo.ListExpiringFlows(ctx, cutoff)
	if err != nil {
		return 0, err
	}
	for _, f := range flows {
		f.State = contracts.FlowStateExpiringWarned
		f.UpdatedAt = s.clock.Now()
		if err := s.repo.SaveFlow(ctx, f); err != nil {
			recovered(ctx, "save_flow_failed", err)
		}
	}
	return len(flows), nil
}

func (s *EnvironmentRegistryService) ListFlows(ctx context.Context, envUID string) ([]contracts.CrossEnvFlow, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_flows", func(ctx context.Context) ([]contracts.CrossEnvFlow, error) {
		return s.listFlows(ctx, envUID)
	})
}

func (s *EnvironmentRegistryService) listFlows(ctx context.Context, envUID string) ([]contracts.CrossEnvFlow, error) {
	return s.repo.ListFlowsByEnv(ctx, envUID)
}

func (s *EnvironmentRegistryService) CreatePromotion(ctx context.Context, targetEnvUID string, req contracts.CreatePromotionRequest) (contracts.Promotion, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_promotion", func(ctx context.Context) (contracts.Promotion, error) {
		if err := traceRule(ctx, contracts.SpanSchemaPrefix+"create_promotion_request", func() error { return contracts.ValidateCreatePromotionRequest(req) }); err != nil {
			return contracts.Promotion{}, err
		}
		return s.evaluatePromotionAndSave(ctx, targetEnvUID, req)
	})
}

func (s *EnvironmentRegistryService) evaluatePromotionAndSave(ctx context.Context, targetEnvUID string, req contracts.CreatePromotionRequest) (contracts.Promotion, error) {
	tgtEnv, srcEnv, tgtType, srcType, err := s.resolvePromotionContext(ctx, targetEnvUID, req.SourceEnv)
	if err != nil {
		return contracts.Promotion{}, err
	}
	tgtClass, err := s.repo.GetEnvClass(ctx, tgtEnv.ClassRef)
	if err != nil {
		return contracts.Promotion{}, err
	}
	if rules.IsFreezeWindowActive(tgtClass.FreezeWindows, s.clock.Now()) {
		req.FreezeActive = true
	}
	if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_promotion_creation", func() error { return rules.ValidatePromotionCreation(srcEnv, tgtEnv, srcType.Name, tgtType, req) }); err != nil {
		return contracts.Promotion{}, err
	}
	if err := s.verifyPromotionArtifactBridge(ctx, tgtEnv.TenantRef, tgtClass.Name, req); err != nil {
		return contracts.Promotion{}, err
	}
	if err := checkPromotionSoak(ctx, req, s.settings.PromoSoakSeconds); err != nil {
		return contracts.Promotion{}, err
	}
	promo := s.buildNewPromotion(tgtEnv, req)
	if err := s.repo.SavePromotion(ctx, promo); err != nil {
		return contracts.Promotion{}, err
	}
	return promo, nil
}

func checkPromotionSoak(ctx context.Context, req contracts.CreatePromotionRequest, minSoakSeconds int64) error {
	if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_promotion_soak_and_attestation", func() error { return rules.ValidatePromotionSoakAndAttestation(req, minSoakSeconds) }); err != nil {
		if req.SoakSeconds > 0 || req.AttestationValid || minSoakSeconds > 0 {
			return err
		}
	}
	return nil
}

func (s *EnvironmentRegistryService) verifyPromotionArtifactBridge(ctx context.Context, tenantRef, className string, req contracts.CreatePromotionRequest) error {
	if s.attestation == nil || req.Emergency {
		return nil
	}
	var admitted bool
	var reason string
	err := instrument.Span(ctx, contracts.SpanPortPrefix+"attestation", func(ctx context.Context) (portErr error) {
		admitted, reason, portErr = s.attestation.VerifyArtifactForPromotion(ctx, tenantRef, req.Digest, className)
		return portErr
	})
	if err != nil || !admitted {
		if reason != "" {
			return fmt.Errorf("%w: %s", rules.ErrPromotionAttestFail, reason)
		}
		return rules.ErrPromotionAttestFail
	}
	return nil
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
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"approve_promotion", func(ctx context.Context) (contracts.Promotion, error) {
		return s.approvePromotion(ctx, id, req)
	})
}

func (s *EnvironmentRegistryService) approvePromotion(ctx context.Context, id string, req contracts.ApprovePromotionRequest) (contracts.Promotion, error) {
	promo, err := s.loadAndValidatePromotionApproval(ctx, id, req)
	if err != nil {
		return contracts.Promotion{}, err
	}
	if s.controlPlane != nil {
		payload, _ := json.Marshal(map[string]string{"digest": promo.Digest, "target_env": promo.TargetEnv, "plan_hash": promo.PlanHash})
		prURL, prErr := s.controlPlane.CommitTerraformAndOpenPR(ctx, "promo-"+promo.TargetEnv, "promo/"+promo.ID, string(payload))
		if prErr != nil {
			return contracts.Promotion{}, prErr
		}
		promo.PRURL = prURL
	}
	return s.persistApprovedPromotion(ctx, promo, req.Approver)
}

func (s *EnvironmentRegistryService) persistApprovedPromotion(ctx context.Context, promo contracts.Promotion, approver string) (contracts.Promotion, error) {
	promo.Approver = approver
	promo.State = contracts.PromotionStateApproved
	promo.RolloutStatus = "READY"
	promo.UpdatedAt = s.clock.Now()
	if err := s.savePromoAndOutbox(ctx, promo, contracts.OutboxEvent{
		AggregateType: "promotion", AggregateID: promo.ID, AggregateVersion: 1,
		EventType: "environment-management.promotion.approved.v1",
	}); err != nil {
		return contracts.Promotion{}, err
	}
	return promo, nil
}

func (s *EnvironmentRegistryService) ExecutePromotionRollout(ctx context.Context, id string, failed bool) (contracts.Promotion, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"execute_promotion_rollout", func(ctx context.Context) (contracts.Promotion, error) {
		return s.executePromotionRollout(ctx, id, failed)
	})
}

func (s *EnvironmentRegistryService) executePromotionRollout(ctx context.Context, id string, failed bool) (contracts.Promotion, error) {
	promo, err := s.repo.GetPromotion(ctx, id)
	if err != nil {
		return contracts.Promotion{}, err
	}
	if err := traceTransition(ctx, "transition_promotion_state", string(promo.State), string(contracts.PromotionStateRollingOut), func() error {
		_, tErr := machines.TransitionPromotionState(promo.State, contracts.PromotionStateRollingOut)
		return tErr
	}); err != nil {
		return contracts.Promotion{}, err
	}
	stepID := applyRolloutOutcome(&promo, failed)
	if s.controlPlane != nil {
		if err := s.executeRolloutStep(ctx, promo, stepID, failed); err != nil {
			return contracts.Promotion{}, err
		}
	}
	promo.UpdatedAt = s.clock.Now()
	if err := s.savePromoAndOutbox(ctx, promo, contracts.OutboxEvent{
		AggregateType: "promotion", AggregateID: promo.ID, AggregateVersion: 2,
		EventType: "environment-management.promotion.rollout.v1",
	}); err != nil {
		return contracts.Promotion{}, err
	}
	return promo, nil
}

func (s *EnvironmentRegistryService) executeRolloutStep(ctx context.Context, promo contracts.Promotion, stepID string, failed bool) error {
	if !failed && strings.TrimSpace(promo.PlanHash) != "" {
		return s.controlPlane.ExecuteStepWithPlan(ctx, promo.TargetEnv, stepID, promo.PlanHash)
	}
	return s.controlPlane.ExecuteStep(ctx, promo.TargetEnv, stepID)
}

func applyRolloutOutcome(promo *contracts.Promotion, failed bool) string {
	if failed {
		promo.State = contracts.PromotionStateRejected
		promo.RolloutStatus = "ROLLED_BACK"
		return "argocd_automated_rollback"
	}
	promo.State = contracts.PromotionStateCompleted
	promo.RolloutStatus = "HEALTHY"
	return "argocd_canary_apply"
}

func (s *EnvironmentRegistryService) loadAndValidatePromotionApproval(ctx context.Context, id string, req contracts.ApprovePromotionRequest) (contracts.Promotion, error) {
	promo, err := s.repo.GetPromotion(ctx, id)
	if err != nil {
		return contracts.Promotion{}, err
	}
	if err := traceTransition(ctx, "transition_promotion_state", string(promo.State), string(contracts.PromotionStateApproved), func() error {
		_, tErr := machines.TransitionPromotionState(promo.State, contracts.PromotionStateApproved)
		return tErr
	}); err != nil {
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
	if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_promotion_approval", func() error { return rules.ValidatePromotionApproval(promo, req, tgtClass.ApproverRoles) }); err != nil {
		return contracts.Promotion{}, err
	}
	return promo, nil
}

func (s *EnvironmentRegistryService) GetPromotion(ctx context.Context, id string) (contracts.Promotion, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_promotion", func(ctx context.Context) (contracts.Promotion, error) {
		return s.getPromotion(ctx, id)
	})
}

func (s *EnvironmentRegistryService) getPromotion(ctx context.Context, id string) (contracts.Promotion, error) {
	return s.repo.GetPromotion(ctx, id)
}

func (s *EnvironmentRegistryService) CreateAccessRequest(ctx context.Context, envUID string, req contracts.CreateAccessRequest) (contracts.AccessRequest, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_access_request", func(ctx context.Context) (contracts.AccessRequest, error) {
		if err := traceRule(ctx, contracts.SpanSchemaPrefix+"create_access_request", func() error { return contracts.ValidateCreateAccessRequest(req) }); err != nil {
			return contracts.AccessRequest{}, err
		}
		env, err := s.repo.GetEnvironment(ctx, envUID)
		if err != nil {
			return contracts.AccessRequest{}, err
		}
		if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_access_request", func() error { return rules.ValidateAccessRequest(req, s.settings.JITMaxSeconds) }); err != nil {
			return contracts.AccessRequest{}, err
		}
		if req.RequiresApproval {
			return s.saveAccessGrant(ctx, env.TenantRef, envUID, req, contracts.AccessGrantStatePendingApproval)
		}
		if s.controlPlane != nil {
			if err := s.controlPlane.RequestPAMGrant(ctx, envUID, req); err != nil {
				return contracts.AccessRequest{}, err
			}
		}
		return s.saveAccessGrant(ctx, env.TenantRef, envUID, req, contracts.AccessGrantStateActive)
	})
}

func (s *EnvironmentRegistryService) ApproveAccessRequest(ctx context.Context, id string, req contracts.ApproveAccessRequest) (contracts.AccessRequest, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"approve_access_request", func(ctx context.Context) (contracts.AccessRequest, error) {
		return s.approveAccessRequest(ctx, id, req)
	})
}

func (s *EnvironmentRegistryService) approveAccessRequest(ctx context.Context, id string, req contracts.ApproveAccessRequest) (contracts.AccessRequest, error) {
	grant, err := s.repo.GetAccessRequest(ctx, id)
	if err != nil {
		return contracts.AccessRequest{}, err
	}
	if strings.EqualFold(strings.TrimSpace(grant.Requester), strings.TrimSpace(req.Approver)) || strings.TrimSpace(req.Approver) == "" {
		return contracts.AccessRequest{}, rules.ErrAccessSelfApproval
	}
	if grant.State != contracts.AccessGrantStatePendingApproval {
		return contracts.AccessRequest{}, rules.ErrAccessNotPending
	}
	if s.controlPlane != nil {
		if err := s.controlPlane.RequestPAMGrant(ctx, grant.EnvUID, contracts.CreateAccessRequest{
			Requester: grant.Requester, Role: grant.Role, Justification: grant.Justification,
			TicketRef: grant.TicketRef, DurationSeconds: grant.DurationSeconds,
		}); err != nil {
			return contracts.AccessRequest{}, err
		}
	}
	now := s.clock.Now()
	grant.Approver = req.Approver
	grant.ApprovedAt = &now
	grant.State = contracts.AccessGrantStateActive
	grant.UpdatedAt = now
	if err := s.repo.SaveAccessRequest(ctx, grant); err != nil {
		return contracts.AccessRequest{}, err
	}
	return grant, nil
}

func (s *EnvironmentRegistryService) saveAccessGrant(ctx context.Context, tenantRef, envUID string, req contracts.CreateAccessRequest, state contracts.AccessGrantState) (contracts.AccessRequest, error) {
	now := s.clock.Now()
	grant := contracts.AccessRequest{
		ID: s.ids.NewID(), TenantRef: tenantRef, EnvUID: envUID, Requester: req.Requester, Role: req.Role,
		Justification: req.Justification, TicketRef: req.TicketRef, DurationSeconds: req.DurationSeconds,
		State: state, ExpiresAt: now.Add(time.Duration(req.DurationSeconds) * time.Second),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.SaveAccessRequest(ctx, grant); err != nil {
		return contracts.AccessRequest{}, err
	}
	return grant, nil
}

func (s *EnvironmentRegistryService) ListAccessGrants(ctx context.Context, envUID string) ([]contracts.AccessRequest, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_access_grants", func(ctx context.Context) ([]contracts.AccessRequest, error) {
		return s.listAccessGrants(ctx, envUID)
	})
}

func (s *EnvironmentRegistryService) listAccessGrants(ctx context.Context, envUID string) ([]contracts.AccessRequest, error) {
	return s.repo.ListAccessRequestsByEnv(ctx, envUID)
}

func (s *EnvironmentRegistryService) RenderEnvironmentTerraform(ctx context.Context, envUID string) (rules.TerraformRenderedConfig, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"render_environment_terraform", func(ctx context.Context) (rules.TerraformRenderedConfig, error) {
		return s.renderEnvironmentTerraform(ctx, envUID)
	})
}

func (s *EnvironmentRegistryService) renderEnvironmentTerraform(ctx context.Context, envUID string) (rules.TerraformRenderedConfig, error) {
	env, err := s.repo.GetEnvironment(ctx, envUID)
	if err != nil {
		return rules.TerraformRenderedConfig{}, err
	}
	envType, err := s.repo.GetEnvType(ctx, env.TypeRef)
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
	return rules.RenderTerraformConfigFull(env, envType, envClass, flows, s.settings)
}

func (s *EnvironmentRegistryService) VerifyEnvironmentPosture(ctx context.Context, envUID string, in *contracts.PostureCheckInput) (contracts.PostureReport, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"verify_environment_posture", func(ctx context.Context) (contracts.PostureReport, error) {
		return s.verifyEnvironmentPosture(ctx, envUID, in)
	})
}

func (s *EnvironmentRegistryService) verifyEnvironmentPosture(ctx context.Context, envUID string, in *contracts.PostureCheckInput) (contracts.PostureReport, error) {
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
	if report.Passed && env.State == contracts.EnvironmentStateProvisioning {
		if next, tErr := machines.TransitionEnvironmentState(env.State, contracts.EnvironmentStateReady); tErr == nil {
			env.State = next
		}
	}
	if !report.Passed {
		env.State = contracts.EnvironmentStateFailedNeedsHuman
		env.PostureStatus = "FAILED"
		env.AuditFindings = violations
	}
	env.UpdatedAt = s.clock.Now()
	if err := s.repo.SaveEnvironment(ctx, env); err != nil {
		recovered(ctx, "save_environment_failed", err)
	}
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
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"render_environment_config", func(ctx context.Context) (contracts.ConfigRenderResult, error) {
		return s.renderEnvironmentConfig(ctx, envUID, req)
	})
}

func (s *EnvironmentRegistryService) renderEnvironmentConfig(ctx context.Context, envUID string, req contracts.ConfigRenderRequest) (contracts.ConfigRenderResult, error) {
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

func (s *EnvironmentRegistryService) BuildDownloadConfigBundle(ctx context.Context, envUID string) (contracts.DownloadConfigBundle, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"build_download_config_bundle", func(ctx context.Context) (contracts.DownloadConfigBundle, error) {
		return s.buildDownloadConfigBundle(ctx, envUID)
	})
}

func (s *EnvironmentRegistryService) buildDownloadConfigBundle(ctx context.Context, envUID string) (contracts.DownloadConfigBundle, error) {
	env, err := s.repo.GetEnvironment(ctx, envUID)
	if err != nil {
		return contracts.DownloadConfigBundle{}, err
	}
	tfCfg, err := s.RenderEnvironmentTerraform(ctx, envUID)
	if err != nil {
		return contracts.DownloadConfigBundle{}, err
	}
	allEnvs, err := s.repo.ListEnvironments(ctx, "")
	if err != nil {
		return contracts.DownloadConfigBundle{}, err
	}
	otherLiterals := collectOtherEnvProjectLiterals(envUID, allEnvs)
	allowedTargets, err := s.collectActiveFlowTargetLiterals(ctx, envUID, allEnvs)
	if err != nil {
		return contracts.DownloadConfigBundle{}, err
	}
	return rules.BuildDownloadConfigBundle(env, tfCfg, otherLiterals, allowedTargets)
}

func (s *EnvironmentRegistryService) GetPreview(ctx context.Context, id string) (contracts.EphemeralPreview, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_preview", func(ctx context.Context) (contracts.EphemeralPreview, error) {
		return s.getPreview(ctx, id)
	})
}

func (s *EnvironmentRegistryService) getPreview(ctx context.Context, id string) (contracts.EphemeralPreview, error) {
	return s.repo.GetPreview(ctx, id)
}

func (s *EnvironmentRegistryService) GetFlow(ctx context.Context, id string) (contracts.CrossEnvFlow, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_flow", func(ctx context.Context) (contracts.CrossEnvFlow, error) {
		return s.getFlow(ctx, id)
	})
}

func (s *EnvironmentRegistryService) getFlow(ctx context.Context, id string) (contracts.CrossEnvFlow, error) {
	return s.repo.GetFlow(ctx, id)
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

func (s *EnvironmentRegistryService) CheckEnvironmentPlanPolicy(ctx context.Context, envUID string, req contracts.TerraformPlanCheckRequest) error {
	return instrument.Span(ctx, contracts.SpanServicePrefix+"check_environment_plan_policy", func(ctx context.Context) error {
		return s.checkEnvironmentPlanPolicy(ctx, envUID, req)
	})
}

func (s *EnvironmentRegistryService) checkEnvironmentPlanPolicy(ctx context.Context, envUID string, req contracts.TerraformPlanCheckRequest) error {
	env, err := s.repo.GetEnvironment(ctx, envUID)
	if err != nil {
		return err
	}
	envClass, err := s.repo.GetEnvClass(ctx, env.ClassRef)
	if err != nil {
		return err
	}
	if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_terraform_plan_policy", func() error { return rules.ValidateTerraformPlanPolicy(env, envClass, req.Resources) }); err != nil {
		if err := emitTypedRegistryEvent(ctx, s, env.TenantRef, contracts.OutboxEvent{
			AggregateType: "environment", AggregateID: env.EnvUID, AggregateVersion: int64(env.Version),
			EventType: "environment-management.terraform.plan_blocked.v1",
		}, map[string]string{"env_uid": envUID, "reason": err.Error()}); err != nil {
			recovered(ctx, "emit_plan_blocked_failed", err)
		}
		return err
	}
	return nil
}

func (s *EnvironmentRegistryService) ScanEnvironmentDrift(ctx context.Context, envUID string) (contracts.TerraformDriftResult, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"scan_environment_drift", func(ctx context.Context) (contracts.TerraformDriftResult, error) {
		return s.scanEnvironmentDrift(ctx, envUID)
	})
}

func (s *EnvironmentRegistryService) scanEnvironmentDrift(ctx context.Context, envUID string) (contracts.TerraformDriftResult, error) {
	if s.controlPlane == nil {
		return contracts.TerraformDriftResult{}, sharedErrors.NewDownstreamUnavailableError("control-plane drift runner unavailable")
	}
	env, err := s.repo.GetEnvironment(ctx, envUID)
	if err != nil {
		return contracts.TerraformDriftResult{}, err
	}
	raw, err := s.controlPlane.TriggerTerraformDrift(ctx, env.TerraformStack)
	if err != nil {
		return contracts.TerraformDriftResult{}, err
	}
	res := rules.ClassifyTerraformDrift(raw.Stack, raw.ExitCode, raw.Findings)
	if res.DriftDetected {
		if outErr := emitTypedRegistryEvent(ctx, s, env.TenantRef, contracts.OutboxEvent{
			AggregateType: "environment", AggregateID: env.EnvUID, AggregateVersion: int64(env.Version),
			EventType: "environment-management.terraform.drift_detected.v1",
		}, res); outErr != nil {
			return res, outErr
		}
	}
	return res, nil
}

func (s *EnvironmentRegistryService) ScanAllEnvironmentsDrift(ctx context.Context) (contracts.DriftScanSummary, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"scan_all_environments_drift", func(ctx context.Context) (contracts.DriftScanSummary, error) {
		return s.scanAllEnvironmentsDrift(ctx)
	})
}

func (s *EnvironmentRegistryService) scanAllEnvironmentsDrift(ctx context.Context) (contracts.DriftScanSummary, error) {
	envs, err := s.repo.ListEnvironments(ctx, "")
	if err != nil {
		return contracts.DriftScanSummary{}, err
	}
	var summary contracts.DriftScanSummary
	for _, env := range envs {
		if env.State == contracts.EnvironmentStateRetired || env.State == contracts.EnvironmentStateRetiring {
			continue
		}
		summary.Scanned++
		res, dErr := s.ScanEnvironmentDrift(ctx, env.EnvUID)
		if dErr == nil && res.DriftDetected {
			summary.DriftCount++
			summary.Results = append(summary.Results, res)
		}
	}
	return summary, nil
}

func (s *EnvironmentRegistryService) BootstrapGCPControlPlane(ctx context.Context, req contracts.BootstrapGCPRequest) (contracts.BootstrapGCPResult, error) {
	return instrument.SpanResult(ctx, "environment-management.service.bootstrap_gcp", func(ctx context.Context) (contracts.BootstrapGCPResult, error) {
		if err := traceRule(ctx, contracts.SpanSchemaPrefix+"bootstrap_gcp_request", func() error { return contracts.ValidateBootstrapGCPRequest(req) }); err != nil {
			return contracts.BootstrapGCPResult{}, err
		}
		if s.controlPlane == nil {
			return contracts.BootstrapGCPResult{}, sharedErrors.NewDownstreamUnavailableError("control-plane gcp bootstrapper unavailable")
		}
		return s.controlPlane.BootstrapGCPControlPlane(ctx, req)
	})
}

func (s *EnvironmentRegistryService) SetEdgeSettingsStore(store ports.EdgeSettingsStore) {
	s.edge = store
}

func (s *EnvironmentRegistryService) PreviewEdgeSettings(ctx context.Context, tenantRef string) (contracts.EdgeSettings, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"preview_edge_settings", func(ctx context.Context) (contracts.EdgeSettings, error) {
		return s.previewEdgeSettings(ctx, tenantRef)
	})
}

func (s *EnvironmentRegistryService) previewEdgeSettings(ctx context.Context, tenantRef string) (contracts.EdgeSettings, error) {
	if s.edge == nil {
		return contracts.EdgeSettings{}, sharedErrors.NewDownstreamUnavailableError("saving preview settings needs a database")
	}
	return s.edge.LoadEdgeSettings(ctx, tenantRef)
}

func (s *EnvironmentRegistryService) SavePreviewEdgeSettings(ctx context.Context, tenantRef, actor string, in contracts.EdgeSettings) (contracts.EdgeSettings, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"save_preview_edge_settings", func(ctx context.Context) (contracts.EdgeSettings, error) {
		return s.savePreviewEdgeSettings(ctx, tenantRef, actor, in)
	})
}

func (s *EnvironmentRegistryService) savePreviewEdgeSettings(ctx context.Context, tenantRef, actor string, in contracts.EdgeSettings) (contracts.EdgeSettings, error) {
	clean, err := in.Normalized()
	if err != nil {
		return clean, sharedErrors.NewValidationError(err.Error())
	}
	if s.edge == nil {
		return clean, sharedErrors.NewDownstreamUnavailableError("saving preview settings needs a database")
	}
	return clean, s.edge.SaveEdgeSettings(ctx, tenantRef, actor, clean)
}

func traceRule(ctx context.Context, name string, fn func() error) error {
	return instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		err := fn()
		decision := contracts.DecisionAllow
		if err != nil {
			decision = contracts.DecisionDeny
		}
		instrument.AddEvent(ctx, contracts.EventRuleDecision, attribute.String(contracts.AttrRuleTable, name), attribute.String(contracts.AttrDecision, decision))
		return err
	})
}

func traceDecision[T any](ctx context.Context, table string, fn func() (T, error)) (T, error) {
	var out T
	err := traceRule(ctx, contracts.SpanRulesPrefix+table, func() (ruleErr error) {
		out, ruleErr = fn()
		return ruleErr
	})
	return out, err
}

func traceTransition(ctx context.Context, table, from, to string, fn func() error) error {
	return instrument.HelperSpan(ctx, contracts.SpanMachinePrefix+table, func(ctx context.Context) error {
		instrument.AddEvent(ctx, contracts.EventStateTransition, attribute.String(contracts.AttrStateFrom, from), attribute.String(contracts.AttrStateTo, to))
		return fn()
	})
}

func recovered(ctx context.Context, kind string, err error) {
	attrs := []attribute.KeyValue{attribute.String(contracts.AttrRecoveryKind, kind)}
	var origin interface{ OriginSpanID() string }
	if errors.As(err, &origin) {
		attrs = append(attrs, attribute.String(contracts.AttrOriginSpanID, origin.OriginSpanID()))
	}
	instrument.AddEvent(ctx, contracts.EventErrorRecovered, attrs...)
	instrument.Log(ctx, observability.LogLevelWarn, "environment-management recovered error", observability.String("kind", kind), observability.String("error", err.Error()))
}

func (s *EnvironmentRegistryService) PageEnvClasses(ctx context.Context, lastID string, limit int) ([]contracts.EnvironmentClass, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"page_env_classes", func(ctx context.Context) ([]contracts.EnvironmentClass, error) {
		return s.repo.PageEnvClasses(ctx, lastID, limit)
	})
}

func (s *EnvironmentRegistryService) PageEnvTypes(ctx context.Context, lastID string, limit int) ([]contracts.EnvironmentType, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"page_env_types", func(ctx context.Context) ([]contracts.EnvironmentType, error) {
		return s.repo.PageEnvTypes(ctx, lastID, limit)
	})
}

func (s *EnvironmentRegistryService) PageEnvironments(ctx context.Context, tenantRef string, lastID string, limit int) ([]contracts.Environment, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"page_environments", func(ctx context.Context) ([]contracts.Environment, error) {
		return s.repo.PageEnvironments(ctx, tenantRef, lastID, limit)
	})
}

func (s *EnvironmentRegistryService) PageFlowsByEnv(ctx context.Context, envUID string, lastID string, limit int) ([]contracts.CrossEnvFlow, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"page_flows", func(ctx context.Context) ([]contracts.CrossEnvFlow, error) {
		return s.repo.PageFlowsByEnv(ctx, envUID, lastID, limit)
	})
}

func (s *EnvironmentRegistryService) PageAccessRequestsByEnv(ctx context.Context, envUID string, lastID string, limit int) ([]contracts.AccessRequest, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"page_access_grants", func(ctx context.Context) ([]contracts.AccessRequest, error) {
		return s.repo.PageAccessRequestsByEnv(ctx, envUID, lastID, limit)
	})
}
