/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT PORTS (V.3 role 08)

 1. Role:
    - Defines outbound ports for tenant project persistence and GCP ResourceManager,
    ServiceUsage, and CloudBilling API orchestration.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
)

type ProjectRepositoryPort interface {
	SaveProject(ctx context.Context, rec contracts.TenantProjectRecord, fromStatus contracts.OnboardingStatus, reason string) error
	GetProject(ctx context.Context, tenantID string, gcpProjectID string) (*contracts.TenantProjectRecord, error)
	ListProjects(ctx context.Context, tenantID string) ([]contracts.TenantProjectRecord, error)
	PageProjects(ctx context.Context, tenantID string, lastID string, limit int) ([]contracts.TenantProjectRecord, error)
}

type GCPProjectProvisionerPort interface {
	CreateProject(ctx context.Context, projectID string, parentResource string) error
	VerifyExistingProject(ctx context.Context, projectID string) error
	LinkBillingAccount(ctx context.Context, projectID string, billingAccountID string) error
	BatchEnableAPIs(ctx context.Context, projectID string, apis []string) error
}
