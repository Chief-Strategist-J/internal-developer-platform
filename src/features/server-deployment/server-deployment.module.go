/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT MODULE (V.3 role 14)

 1. Role:
    - Assembles the store, SSH adapter, service, routes, outbox relay and shutdown of running deployments.
*/
package serverdeployment

import (
	"context"
	"database/sql"
	"net/http"

	restv1 "internal-developer-platform/src/features/server-deployment/internal/api/rest/v1"
	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/queries"
	"internal-developer-platform/src/features/server-deployment/internal/service"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                    *sql.DB
	Config                Config
	Keys                  Keys
	Source                Source
	Runs                  Runs
	DNS                   DNS
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	Broker                *messaging.Publisher
}

type ServerDeploymentModule struct {
	router     *restv1.Router
	lifecycles []kernel.Lifecycle
}

type deployments struct{ svc *service.Service }

func (d deployments) Name() string                { return contracts.FeatureName + ".deployments" }
func (d deployments) Start(context.Context) error { return nil }
func (d deployments) Stop(ctx context.Context) error {
	d.svc.Cancel()
	done := make(chan struct{})
	go func() { d.svc.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (d deployments) Ready() bool { return true }

func BuildModule(deps ModuleDeps) *ServerDeploymentModule {
	svc := service.New(deps.Config, service.Deps{
		Store: adapters.NewPostgresStore(deps.DB), SSH: adapters.NewSSHAdapter(deps.Config), Images: adapters.DockerImages{},
		Keys: deps.Keys, Source: deps.Source, Runs: deps.Runs, DNS: deps.DNS,
	})
	lifecycles := []kernel.Lifecycle{deployments{svc: svc}}
	if deps.Broker != nil {
		lifecycles = append(lifecycles, messaging.NewOutboxRelay(deps.DB, deps.Broker, messaging.Outbox{
			Source: contracts.FeatureName, ReadScope: queries.RelayReadScope, Select: queries.RelaySelect, ResetScope: queries.RelayResetScope,
			TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
		}))
	}
	return &ServerDeploymentModule{router: restv1.NewRouter(svc, deps.RBACMiddleware, deps.IdempotencyMiddleware), lifecycles: lifecycles}
}

func (m *ServerDeploymentModule) Name() string                         { return contracts.FeatureName }
func (m *ServerDeploymentModule) RegisterRoutes(mux *http.ServeMux)    { m.router.RegisterRoutes(mux) }
func (m *ServerDeploymentModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *ServerDeploymentModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *ServerDeploymentModule) Provides() []string                   { return nil }
