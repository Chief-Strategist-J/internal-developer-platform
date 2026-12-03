/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT REGISTRY PORTS (V.3 role 08)

 1. Role:
    - Defines the repository port for EnvironmentClass, EnvironmentType, Environment,
      EphemeralPreview, CrossEnvFlow, Promotion, AccessRequest, and retired project IDs.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
)

type EnvironmentRegistryRepositoryPort interface {
	UpsertEnvClass(ctx context.Context, c contracts.EnvironmentClass) error
	GetEnvClass(ctx context.Context, idOrName string) (contracts.EnvironmentClass, error)
	ListEnvClasses(ctx context.Context) ([]contracts.EnvironmentClass, error)

	UpsertEnvType(ctx context.Context, t contracts.EnvironmentType) error
	GetEnvType(ctx context.Context, idOrName string) (contracts.EnvironmentType, error)
	ListEnvTypes(ctx context.Context) ([]contracts.EnvironmentType, error)

	SaveEnvironment(ctx context.Context, env contracts.Environment) error
	GetEnvironment(ctx context.Context, envUID string) (contracts.Environment, error)
	ListEnvironments(ctx context.Context, tenantRef string) ([]contracts.Environment, error)

	IsProjectIDRetired(ctx context.Context, projectID string) (bool, error)
	RetireProjectID(ctx context.Context, projectID string, retiredAt time.Time) error

	SavePreview(ctx context.Context, p contracts.EphemeralPreview) error
	GetPreview(ctx context.Context, id string) (contracts.EphemeralPreview, error)
	ListExpiredPreviews(ctx context.Context, now time.Time) ([]contracts.EphemeralPreview, error)

	SaveFlow(ctx context.Context, f contracts.CrossEnvFlow) error
	GetFlow(ctx context.Context, id string) (contracts.CrossEnvFlow, error)
	ListFlowsByEnv(ctx context.Context, envUID string) ([]contracts.CrossEnvFlow, error)

	SavePromotion(ctx context.Context, p contracts.Promotion) error
	GetPromotion(ctx context.Context, id string) (contracts.Promotion, error)

	SaveAccessRequest(ctx context.Context, a contracts.AccessRequest) error
	ListAccessRequestsByEnv(ctx context.Context, envUID string) ([]contracts.AccessRequest, error)
}
