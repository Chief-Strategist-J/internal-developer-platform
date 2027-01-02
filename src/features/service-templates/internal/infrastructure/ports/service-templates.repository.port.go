/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES REPOSITORY PORT

 1. Role:
    - Declares the persistence boundary for template versions, scaffold requests, service lineage,
    upgrade PRs, and transactional outbox events.
 2. Invariants:
    - Atomic *WithOutbox methods persist entity mutations and outbox events in one transaction.
    - No SQL or database/sql types leak across this port.
    - Zero comments below package declaration.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/shared/types"
)

type TemplateRepositoryPort interface {
	types.OwnershipSource
	UpsertTenantRef(ctx context.Context, tenantID string, status string, now time.Time) error
	SaveTemplateVersionWithOutbox(ctx context.Context, tpl contracts.TemplateVersion, evt contracts.OutboxEvent) error
	GetTemplateVersionByID(ctx context.Context, tenantID string, id string) (*contracts.TemplateVersion, error)
	ListTemplateVersions(ctx context.Context, filter contracts.TemplateFilter) ([]contracts.TemplateVersion, error)
	UpdateTemplateLifecycleWithOutbox(ctx context.Context, tpl contracts.TemplateVersion, expectedVer int64, evt contracts.OutboxEvent) error

	CreateScaffoldRequest(ctx context.Context, req contracts.ScaffoldRequest) error
	GetScaffoldRequestByID(ctx context.Context, tenantID string, id string) (*contracts.ScaffoldRequest, error)
	GetScaffoldRequestByIdempotency(ctx context.Context, tenantID string, key string) (*contracts.ScaffoldRequest, error)
	ListExistingServiceNames(ctx context.Context, tenantID string) ([]string, error)
	UpdateScaffoldProgress(ctx context.Context, req contracts.ScaffoldRequest, expectedVer int64) error
	CompleteScaffoldWithLineageAndOutbox(ctx context.Context, req contracts.ScaffoldRequest, lineage contracts.ServiceLineage, evt contracts.OutboxEvent) error

	GetLineageByService(ctx context.Context, tenantID string, serviceName string) (*contracts.ServiceLineage, error)
	ListLineageByTemplate(ctx context.Context, filter contracts.LineageFilter) ([]contracts.ServiceLineage, error)

	SaveUpgradePRWithOutbox(ctx context.Context, pr contracts.UpgradePR, lineage contracts.ServiceLineage, evt contracts.OutboxEvent) error
	GetUpgradePRByID(ctx context.Context, tenantID string, id string) (*contracts.UpgradePR, error)
	UpdateUpgradePRWithOutbox(ctx context.Context, pr contracts.UpgradePR, expectedVer int64, evt contracts.OutboxEvent) error
}
