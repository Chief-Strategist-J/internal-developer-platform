/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MODULE (V.3 role 15, G-11, X-05)

 1. Role:
    - Assembles the Loki and Tempo adapters, the service and the router; returns the kernel.Module surface.
 2. Invariants:
    - No business logic, no lifecycles, no persistence of its own: telemetry lives in Loki and Tempo.
    - An unconfigured store URL makes its route answer 503.
    - Zero inline comments below this header.
*/
package centralizedobservability

import (
	"net/http"

	restv1 "internal-developer-platform/src/features/centralized-observability/internal/api/rest/v1"
	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	Config         Config
	RBACMiddleware *middleware.RBACMiddleware
}

type CentralizedObservabilityModule struct {
	router *restv1.ObservabilityRouter
}

func BuildModule(deps ModuleDeps) *CentralizedObservabilityModule {
	cfg := deps.Config.WithDefaults()
	client := resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.Timeout, BlockRedirects: true})
	svc := service.NewObservabilityService(
		adapters.NewLokiAdapter(cfg.LokiURL, client),
		adapters.NewTempoAdapter(cfg.TempoURL, client),
	)
	handler := restv1.NewObservabilityHandler(svc, cfg.MaxLookback)
	return &CentralizedObservabilityModule{router: restv1.NewObservabilityRouter(handler, deps.RBACMiddleware)}
}

func (m *CentralizedObservabilityModule) Name() string { return contracts.FeatureName }

func (m *CentralizedObservabilityModule) Routes() []kernel.Route { return m.router.KernelRoutes() }

func (m *CentralizedObservabilityModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
}

func (m *CentralizedObservabilityModule) EventHandlers() []kernel.EventHandler { return nil }

func (m *CentralizedObservabilityModule) Lifecycles() []kernel.Lifecycle { return nil }

func (m *CentralizedObservabilityModule) Provides() []string { return nil }
