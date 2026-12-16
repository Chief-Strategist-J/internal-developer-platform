/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MODULE (V.3 role 15, G-11, X-05, H-86)

 1. Role:
    - Assembles the Loki and Tempo adapters, the service and the router; returns the kernel.Module surface.
 2. Invariants:
    - No business logic, no lifecycles, no persistence of its own: telemetry lives in Loki and Tempo.
    - Starting enabled with any owner-declared value missing is a startup error that names every missing key.
    - HTTP clients arrive by injection, one per store, so a slow store cannot exhaust the other (I-92).
    - The kill switch starts from configuration and is flipped at runtime with SetEnabled; off answers 503 on every route.
    - Zero inline comments below this header.
*/
package centralizedobservability

import (
	"fmt"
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
	LokiClient     *http.Client
	TempoClient    *http.Client
}

type CentralizedObservabilityModule struct {
	router *restv1.ObservabilityRouter
	kill   *contracts.KillSwitch
}

func BuildModule(deps ModuleDeps) (*CentralizedObservabilityModule, error) {
	cfg := deps.Config
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", contracts.FeatureName, err)
	}
	if cfg.Enabled && (deps.LokiClient == nil || deps.TempoClient == nil) {
		return nil, fmt.Errorf("%s: store HTTP clients must be injected", contracts.FeatureName)
	}
	opts := adapters.VendorOptions{Timeout: cfg.RequestTimeout, MaxBytes: cfg.MaxResponseBytes}
	svc := service.NewObservabilityService(
		adapters.NewLokiAdapter(cfg.LokiURL, orDefault(deps.LokiClient, cfg), opts),
		adapters.NewTempoAdapter(cfg.TempoURL, orDefault(deps.TempoClient, cfg), opts),
		cfg.Bounds(),
	)
	kill := contracts.NewKillSwitch(cfg.Enabled)
	handler := restv1.NewObservabilityHandler(svc, cfg.Limits())
	return &CentralizedObservabilityModule{router: restv1.NewObservabilityRouter(handler, deps.RBACMiddleware, kill), kill: kill}, nil
}

func orDefault(client *http.Client, cfg Config) *http.Client {
	if client == nil {
		return resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.RequestTimeout})
	}
	return client
}

func (m *CentralizedObservabilityModule) SetEnabled(enabled bool) { m.kill.Set(enabled) }

func (m *CentralizedObservabilityModule) Enabled() bool { return m.kill.Enabled() }

func (m *CentralizedObservabilityModule) Name() string { return contracts.FeatureName }

func (m *CentralizedObservabilityModule) Routes() []kernel.Route { return m.router.KernelRoutes() }

func (m *CentralizedObservabilityModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
}

func (m *CentralizedObservabilityModule) EventHandlers() []kernel.EventHandler { return nil }

func (m *CentralizedObservabilityModule) Lifecycles() []kernel.Lifecycle { return nil }

func (m *CentralizedObservabilityModule) Provides() []string { return nil }
