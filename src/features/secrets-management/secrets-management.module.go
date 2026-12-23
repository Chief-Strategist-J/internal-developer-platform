/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT MODULE (V.3 role 15, G-11, X-05)

 1. Role:
    - Assembles adapters, service, the outbox relay and the lease sweeper lifecycles; returns the kernel.Module surface.
 2. Invariants:
    - No business logic; lifecycles are returned, never started here (G-11).
    - Without a Publisher no relay runs, so audit events stay unpublished in the outbox instead of being dropped.
    - Zero inline comments below this header.
*/
package secretsmanagement

import (
	"database/sql"
	"net/http"

	"internal-developer-platform/src/features/secrets-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/secrets-management/internal/service"
	"internal-developer-platform/src/infra/clients/kms"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB        *sql.DB
	Config    Config
	KMS       kms.KMSClientPort
	Publisher EventPublisher

	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type SecretsManagementModule struct {
	secrets    Secrets
	lifecycles []kernel.Lifecycle
	router     *restv1.SecretsRouter
}

func BuildModule(deps ModuleDeps) (*SecretsManagementModule, error) {
	cfg := deps.Config.WithDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	svc := service.NewSecretsService(service.Deps{
		Repo:      adapters.NewPostgresAdapter(deps.DB),
		Keys:      adapters.NewKMSKeyWrap(deps.KMS),
		Publisher: deps.Publisher,
		Databases: adapters.NewPostgresProvisionerWithEnv(cfg.UpstreamTimeoutSeconds, cfg.Environment),
		Runtime:   contracts.DefaultRuntime(),
		Config:    cfg,
	})
	router := restv1.NewSecretsRouter(restv1.NewSecretsHandler(svc, cfg.MaxListLimit), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	module := &SecretsManagementModule{secrets: svc, router: router}
	if deps.Publisher != nil {
		relay := lifecycle.NewOutboxRelayLifecycle(svc, cfg)
		relay.SetExclusive(db.NewExclusive(deps.DB, relay.Name()))
		module.lifecycles = []kernel.Lifecycle{relay}
	}
	if deps.DB != nil {
		sweeper := lifecycle.NewLeaseSweeperLifecycle(svc, cfg)
		sweeper.SetExclusive(db.NewExclusive(deps.DB, sweeper.Name()))
		module.lifecycles = append(module.lifecycles, sweeper)
	}
	return module, nil
}

func (m *SecretsManagementModule) Name() string { return contracts.FeatureName }

func (m *SecretsManagementModule) Routes() []kernel.Route { return m.router.KernelRoutes() }

func (m *SecretsManagementModule) RegisterRoutes(mux *http.ServeMux) { m.router.RegisterRoutes(mux) }

func (m *SecretsManagementModule) EventHandlers() []kernel.EventHandler { return nil }

func (m *SecretsManagementModule) Lifecycles() []kernel.Lifecycle { return m.lifecycles }

func (m *SecretsManagementModule) Provides() []string { return nil }

func (m *SecretsManagementModule) Secrets() Secrets { return m.secrets }
