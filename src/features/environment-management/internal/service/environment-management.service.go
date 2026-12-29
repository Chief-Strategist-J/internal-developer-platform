/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT SERVICE (V.3 role 06)

 1. Role:
    - Orchestrates API-driven GCP project initialization (CREATE_NEW and ATTACH_EXISTING),
    enables required APIs, links billing, and persists tenant project bindings.
 2. Invariants:
    - Fail-closed when provisioner is nil or GCP API call fails.
    - Zero inline comments below this header; <= 30 lines per function.
*/
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/machines"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type EnvironmentManagementService struct {
	repo        ports.ProjectRepositoryPort
	provisioner ports.GCPProjectProvisionerPort
	clock       ports.ClockPort
	billing     ports.TenantBillingPort
}

func (s *EnvironmentManagementService) SetBillingPort(billing ports.TenantBillingPort) {
	s.billing = billing
}

// Environment creation reads the tenant billing account, so the one entered at onboarding is recorded there.
func (s *EnvironmentManagementService) recordBillingAccount(ctx context.Context, cmd contracts.InitializeProjectCommand) error {
	if s.billing == nil || cmd.BillingAccountID == "" {
		return nil
	}
	return s.billing.UpsertTenantBillingAccount(ctx, cmd.TenantID, cmd.BillingAccountID)
}

func NewEnvironmentManagementService(repo ports.ProjectRepositoryPort, provisioner ports.GCPProjectProvisionerPort) *EnvironmentManagementService {
	return &EnvironmentManagementService{repo: repo, provisioner: provisioner}
}

func NewEnvironmentManagementServiceWithClock(repo ports.ProjectRepositoryPort, provisioner ports.GCPProjectProvisionerPort, clock ports.ClockPort) *EnvironmentManagementService {
	return &EnvironmentManagementService{repo: repo, provisioner: provisioner, clock: clock}
}

func (s *EnvironmentManagementService) now() time.Time {
	if s.clock != nil {
		return s.clock.Now()
	}
	return time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
}

func newID(prefix string) string {
	b := make([]byte, 13)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (s *EnvironmentManagementService) InitializeProject(ctx context.Context, cmd contracts.InitializeProjectCommand) (contracts.TenantProjectRecord, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"initialize_project", func(ctx context.Context) (contracts.TenantProjectRecord, error) {
		return s.initializeProject(ctx, cmd)
	}, attribute.String("tenant.id", cmd.TenantID), attribute.String("gcp.project_id", cmd.GCPProjectID))
}

func (s *EnvironmentManagementService) initializeProject(ctx context.Context, cmd contracts.InitializeProjectCommand) (contracts.TenantProjectRecord, error) {
	if err := traceRule(ctx, contracts.SpanSchemaPrefix+"initialize_project", func() error { return contracts.ValidateInitializeProjectCommand(cmd) }); err != nil {
		return contracts.TenantProjectRecord{}, err
	}
	if s.provisioner == nil || s.repo == nil {
		return contracts.TenantProjectRecord{}, errors.NewDownstreamUnavailableError("environment-management dependencies unavailable: fail-closed")
	}
	existing, err := s.repo.GetProject(ctx, cmd.TenantID, cmd.GCPProjectID)
	if err != nil {
		return contracts.TenantProjectRecord{}, err
	}
	if existing != nil && existing.Status == contracts.OnboardingStatusActive {
		return *existing, s.recordBillingAccount(ctx, cmd)
	}
	return s.provisionAndSave(ctx, cmd, existing)
}

func (s *EnvironmentManagementService) provisionAndSave(ctx context.Context, cmd contracts.InitializeProjectCommand, existing *contracts.TenantProjectRecord) (contracts.TenantProjectRecord, error) {
	rec := s.buildInitialProjectRecord(cmd, existing)
	if tErr := traceTransition(ctx, "onboarding", string(contracts.OnboardingStatusPending), string(contracts.OnboardingStatusProvisioning), func() error {
		_, tErr := machines.TransitionOnboardingState(contracts.OnboardingStatusPending, contracts.OnboardingStatusProvisioning)
		return tErr
	}); tErr != nil {
		return contracts.TenantProjectRecord{}, tErr
	}
	if err := s.repo.SaveProject(ctx, rec, contracts.OnboardingStatusPending, "onboarding started"); err != nil {
		return contracts.TenantProjectRecord{}, err
	}
	if stepErr := s.executeGCPSteps(ctx, cmd, rec.EnabledAPIs); stepErr != nil {
		rec.Status = contracts.OnboardingStatusFailed
		rec.ErrorMessage = stepErr.Error()
		rec.UpdatedAt = s.now()
		if err := s.repo.SaveProject(ctx, rec, contracts.OnboardingStatusProvisioning, stepErr.Error()); err != nil {
			recovered(ctx, "failure_status_not_persisted", err)
		}
		return rec, stepErr
	}
	rec.Status = contracts.OnboardingStatusActive
	rec.ErrorMessage = ""
	rec.UpdatedAt = s.now()
	if err := s.repo.SaveProject(ctx, rec, contracts.OnboardingStatusProvisioning, "gcp apis and billing initialized"); err != nil {
		return contracts.TenantProjectRecord{}, err
	}
	return rec, s.recordBillingAccount(ctx, cmd)
}

func (s *EnvironmentManagementService) buildInitialProjectRecord(cmd contracts.InitializeProjectCommand, existing *contracts.TenantProjectRecord) contracts.TenantProjectRecord {
	apis := cmd.RequiredAPIs
	if len(apis) == 0 {
		apis = contracts.DefaultRequiredGCPAPIs
	}
	now := s.now()
	rec := contracts.TenantProjectRecord{
		ID: newID("proj"), PublicID: newID("tproj"), TenantID: cmd.TenantID, GCPProjectID: cmd.GCPProjectID,
		ParentResource: cmd.ParentResource, BillingAccountID: cmd.BillingAccountID, Mode: cmd.Mode,
		Status: contracts.OnboardingStatusProvisioning, EnabledAPIs: apis, CreatedAt: now, UpdatedAt: now,
	}
	if existing != nil {
		rec.ID = existing.ID
		rec.PublicID = existing.PublicID
		rec.CreatedAt = existing.CreatedAt
	}
	return rec
}

func (s *EnvironmentManagementService) executeGCPSteps(ctx context.Context, cmd contracts.InitializeProjectCommand, apis []string) error {
	var err error
	if cmd.Mode == contracts.OnboardingModeCreateNew {
		err = s.provisioner.CreateProject(ctx, cmd.GCPProjectID, cmd.ParentResource)
	} else {
		err = s.provisioner.VerifyExistingProject(ctx, cmd.GCPProjectID)
	}
	if err == nil && cmd.BillingAccountID != "" {
		err = s.provisioner.LinkBillingAccount(ctx, cmd.GCPProjectID, cmd.BillingAccountID)
	}
	if err == nil {
		err = s.provisioner.BatchEnableAPIs(ctx, cmd.GCPProjectID, apis)
	}
	return err
}

func (s *EnvironmentManagementService) ListProjects(ctx context.Context, tenantID string) ([]contracts.TenantProjectRecord, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_projects", func(ctx context.Context) ([]contracts.TenantProjectRecord, error) {
		return s.listProjects(ctx, tenantID)
	})
}

func (s *EnvironmentManagementService) listProjects(ctx context.Context, tenantID string) ([]contracts.TenantProjectRecord, error) {
	if s.repo == nil {
		return nil, errors.NewDownstreamUnavailableError("repository unavailable")
	}
	if tenantID == "" {
		return nil, errors.NewValidationError("tenantId is required")
	}
	return s.repo.ListProjects(ctx, tenantID)
}

func (s *EnvironmentManagementService) PageProjects(ctx context.Context, tenantID string, lastID string, limit int) ([]contracts.TenantProjectRecord, error) {
	if s.repo == nil {
		return nil, errors.NewDownstreamUnavailableError("repository unavailable")
	}
	if tenantID == "" {
		return nil, errors.NewValidationError("tenantId is required")
	}
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"page_projects", func(ctx context.Context) ([]contracts.TenantProjectRecord, error) {
		return s.repo.PageProjects(ctx, tenantID, lastID, limit)
	})
}
