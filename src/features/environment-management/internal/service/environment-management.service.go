/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT SERVICE (V.3 role 07)

 1. Role:
    - Orchestrates API-driven GCP project initialization (CREATE_NEW and ATTACH_EXISTING),
      enables required APIs, links billing, and persists tenant project bindings.
 2. Invariants:
    - Fail-closed when provisioner is nil or GCP API call fails.
    - Zero inline comments below this header.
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
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

type EnvironmentManagementService struct {
	repo        ports.ProjectRepositoryPort
	provisioner ports.GCPProjectProvisionerPort
}

func NewEnvironmentManagementService(repo ports.ProjectRepositoryPort, provisioner ports.GCPProjectProvisionerPort) *EnvironmentManagementService {
	return &EnvironmentManagementService{repo: repo, provisioner: provisioner}
}

func newID(prefix string) string {
	b := make([]byte, 13)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (s *EnvironmentManagementService) InitializeProject(ctx context.Context, cmd contracts.InitializeProjectCommand) (contracts.TenantProjectRecord, error) {
	return observability.RunTraced(ctx, "environment_management.initialize_project", func(spanCtx context.Context) (contracts.TenantProjectRecord, error) {
		if err := contracts.ValidateInitializeProjectCommand(cmd); err != nil {
			return contracts.TenantProjectRecord{}, err
		}
		if s.provisioner == nil || s.repo == nil {
			return contracts.TenantProjectRecord{}, errors.NewDownstreamUnavailableError("environment-management dependencies unavailable: fail-closed")
		}
		existing, err := s.repo.GetProject(spanCtx, cmd.TenantID, cmd.GCPProjectID)
		if err != nil {
			return contracts.TenantProjectRecord{}, err
		}
		if existing != nil && existing.Status == contracts.OnboardingStatusActive {
			return *existing, nil
		}

		apis := cmd.RequiredAPIs
		if len(apis) == 0 {
			apis = contracts.DefaultRequiredGCPAPIs
		}
		now := time.Now().UTC()
		rec := contracts.TenantProjectRecord{
			ID:               newID("proj"),
			PublicID:         newID("tproj"),
			TenantID:         cmd.TenantID,
			GCPProjectID:     cmd.GCPProjectID,
			ParentResource:   cmd.ParentResource,
			BillingAccountID: cmd.BillingAccountID,
			Mode:             cmd.Mode,
			Status:           contracts.OnboardingStatusProvisioning,
			EnabledAPIs:      apis,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		if existing != nil {
			rec.ID = existing.ID
			rec.PublicID = existing.PublicID
			rec.CreatedAt = existing.CreatedAt
		}
		if _, tErr := machines.TransitionOnboardingState(contracts.OnboardingStatusPending, contracts.OnboardingStatusProvisioning); tErr != nil {
			return contracts.TenantProjectRecord{}, tErr
		}
		if err := s.repo.SaveProject(spanCtx, rec, contracts.OnboardingStatusPending, "onboarding started"); err != nil {
			return contracts.TenantProjectRecord{}, err
		}

		var stepErr error
		if cmd.Mode == contracts.OnboardingModeCreateNew {
			stepErr = s.provisioner.CreateProject(spanCtx, cmd.GCPProjectID, cmd.ParentResource)
		} else {
			stepErr = s.provisioner.VerifyExistingProject(spanCtx, cmd.GCPProjectID)
		}
		if stepErr == nil && cmd.BillingAccountID != "" {
			stepErr = s.provisioner.LinkBillingAccount(spanCtx, cmd.GCPProjectID, cmd.BillingAccountID)
		}
		if stepErr == nil {
			stepErr = s.provisioner.BatchEnableAPIs(spanCtx, cmd.GCPProjectID, apis)
		}

		if stepErr != nil {
			rec.Status = contracts.OnboardingStatusFailed
			rec.ErrorMessage = stepErr.Error()
			rec.UpdatedAt = time.Now().UTC()
			_ = s.repo.SaveProject(spanCtx, rec, contracts.OnboardingStatusProvisioning, stepErr.Error())
			return rec, stepErr
		}

		rec.Status = contracts.OnboardingStatusActive
		rec.ErrorMessage = ""
		rec.UpdatedAt = time.Now().UTC()
		if err := s.repo.SaveProject(spanCtx, rec, contracts.OnboardingStatusProvisioning, "gcp apis and billing initialized"); err != nil {
			return contracts.TenantProjectRecord{}, err
		}
		return rec, nil
	}, attribute.String("tenant.id", cmd.TenantID), attribute.String("gcp.project_id", cmd.GCPProjectID))
}

func (s *EnvironmentManagementService) ListProjects(ctx context.Context, tenantID string) ([]contracts.TenantProjectRecord, error) {
	if s.repo == nil {
		return nil, errors.NewDownstreamUnavailableError("repository unavailable")
	}
	if tenantID == "" {
		return nil, errors.NewValidationError("tenantId is required")
	}
	return s.repo.ListProjects(ctx, tenantID)
}
