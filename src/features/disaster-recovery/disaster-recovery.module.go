/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DISASTER RECOVERY MODULE (V.3 role 15, X-05)

 1. Role:
    - Assembles Postgres store, cloud DR adapters, REST handler/router, and ReadinessProberLifecycle.
 2. Invariants:
    - Zero goroutines or tickers created during BuildModule (G-11).
    - Zero comments below this header.
*/
package disasterrecovery

import (
	"context"
	"database/sql"
	"internal-developer-platform/src/infra/db"
	"net/http"
	"time"

	cliv1 "internal-developer-platform/src/features/disaster-recovery/internal/api/cli/v1"
	restv1 "internal-developer-platform/src/features/disaster-recovery/internal/api/rest/v1"
	"internal-developer-platform/src/features/disaster-recovery/internal/infrastructure/adapters"
	drLifecycle "internal-developer-platform/src/features/disaster-recovery/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/disaster-recovery/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                    *sql.DB
	Config                *config.AppConfig
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type DisasterRecoveryModule struct {
	svc        *service.DisasterRecoveryService
	bridge     DRBridgeProvider
	handler    *restv1.DisasterRecoveryHandler
	router     *restv1.DisasterRecoveryRouter
	cliHandler *cliv1.DisasterRecoveryCLIHandler
	lifecycles []kernel.Lifecycle
}

type drBridgeProviderImpl struct {
	svc *service.DisasterRecoveryService
}

func (b *drBridgeProviderImpl) IsWorkloadFenced(ctx context.Context, tenantID, workloadID string) (bool, error) {
	if b.svc == nil {
		return true, instrument.Originate("internal", errors.NewInternalError("disaster recovery bridge service uninitialized: fail-closed fencing enforced"))
	}
	epoch, err := b.svc.GetFencingEpoch(ctx, workloadID)
	if err != nil {
		return true, err
	}
	if epoch != nil && epoch.Epoch > 0 {
		return true, nil
	}
	return false, nil
}

func (b *drBridgeProviderImpl) GetFencingEpoch(ctx context.Context, datasetID string) (int64, error) {
	if b.svc == nil {
		return 0, nil
	}
	rec, err := b.svc.GetFencingEpoch(ctx, datasetID)
	if err != nil || rec == nil {
		return 0, err
	}
	return rec.Epoch, nil
}

func BuildModule(deps ModuleDeps) *DisasterRecoveryModule {
	store := adapters.NewPostgresDRRepositoryAdapter(deps.DB)
	cloud := resolveCloudDR(deps.Config)
	svc := service.NewDisasterRecoveryService(service.ServiceDeps{
		Store: store, DB: cloud, Traffic: cloud, Cluster: cloud, Secret: cloud, Probe: cloud,
	})
	handler := restv1.NewDisasterRecoveryHandler(svc)
	router := restv1.NewDisasterRecoveryRouterWithIdempotency(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	bridge := &drBridgeProviderImpl{svc: svc}
	var cliBaseURL, cliTenantID, cliToken string
	if deps.Config != nil {
		cliBaseURL = deps.Config.DRCLI.APIBaseURL
		cliTenantID = deps.Config.DRCLI.TenantID
		cliToken = deps.Config.DRCLI.AuthToken
	}
	cliHandler := cliv1.NewDisasterRecoveryCLIHandlerWithConfig(cliBaseURL, cliTenantID, cliToken)
	prober := drLifecycle.NewReadinessProberLifecycle(svc, 30*time.Second)
	prober.SetExclusive(db.NewExclusive(deps.DB, prober.Name()))
	lifecycles := []kernel.Lifecycle{prober}
	return &DisasterRecoveryModule{
		svc:        svc,
		bridge:     bridge,
		handler:    handler,
		router:     router,
		cliHandler: cliHandler,
		lifecycles: lifecycles,
	}
}

func resolveCloudDR(cfg *config.AppConfig) adapters.CloudDRProvider {
	if cfg == nil || cfg.GCP.ProjectID == "" {
		return adapters.NewUnconfiguredCloudDRAdapter()
	}
	return adapters.NewGoogleCloudDRAdapterWithConfig(adapters.GoogleCloudDRConfig{
		ProjectID: cfg.GCP.ProjectID, SQLAdminBaseURL: cfg.GCP.CloudSQLAdminURL, DNSBaseURL: cfg.GCP.CloudDNSURL,
		OAuthAccessToken: cfg.GCP.OAuthAccessToken, CloudDNSZone: cfg.GCP.CloudDNSZone, CloudDNSRecordName: cfg.GCP.CloudDNSRecordName,
		StandbyLBIP: cfg.GCP.StandbyLBIP, PrimaryLBIP: cfg.GCP.PrimaryLBIP, AllowedHosts: cfg.GCP.AllowedAPIBaseURLs,
	})
}

func (m *DisasterRecoveryModule) Name() string                         { return "disaster-recovery" }
func (m *DisasterRecoveryModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *DisasterRecoveryModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *DisasterRecoveryModule) Provides() []string                   { return nil }
func (m *DisasterRecoveryModule) BridgeProvider() DRBridgeProvider     { return m.bridge }

func (m *DisasterRecoveryModule) ExecuteCLI(ctx context.Context, args []string) int {
	if m.cliHandler == nil {
		return 1
	}
	return m.cliHandler.Execute(ctx, args)
}

func (m *DisasterRecoveryModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}
