/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing MODULE (V.3 role 15)

  - Assembles repository, service, handler and router from injected infra.
  - Starts no goroutines or connections.
*/
package routing

import (
	"database/sql"
	"net/http"

	restv1 "internal-developer-platform/src/features/routing/internal/api/rest/v1"
	"internal-developer-platform/src/features/routing/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/routing/internal/service"
	"internal-developer-platform/src/shared/kernel"
)

var _ kernel.Module = (*RoutingModule)(nil)

type ModuleDeps struct {
	DB *sql.DB
}

type RoutingModule struct {
	router *restv1.RoutingRouter
}

func BuildModule(deps ModuleDeps) *RoutingModule {
	repo := adapters.NewPostgresRoutingRepositoryAdapter(deps.DB)
	svc := service.NewRoutingService(repo)
	handler := restv1.NewRoutingHandler(svc)
	return &RoutingModule{router: restv1.NewRoutingRouter(handler)}
}

func (m *RoutingModule) Name() string                         { return "routing" }
func (m *RoutingModule) Routes() []kernel.Route               { return nil }
func (m *RoutingModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *RoutingModule) Lifecycles() []kernel.Lifecycle       { return nil }
func (m *RoutingModule) Provides() []string                   { return nil }

func (m *RoutingModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
}
