/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION MODULE (V.3 role 15, X-05, G-11)

1. Purpose:
   - Assembles repository adapter, service, handler and router and conforms to kernel.Module. The
     Postgres adapter is the only repository.
2. Invariants:
   - Pure construction: zero goroutines, tickers or connections (G-11). The only lifecycle is the outbox relay.
   - Zero inline comments below this header.
*/

package costallocation

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	stderrors "errors"
	"net/http"
	"time"

	restv1 "internal-developer-platform/src/features/cost-allocation/internal/api/rest/v1"
	"internal-developer-platform/src/features/cost-allocation/internal/domain/rules"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/ports"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/queries"
	"internal-developer-platform/src/features/cost-allocation/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	Broker                *messaging.Publisher
	DB                    *sql.DB
	Config                *config.AppConfig
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	CatalogBridge         CatalogLabelBridge
	OperatorTenantID      string
}

type CostAllocationModule struct {
	svc           *service.CostAllocationService
	cloudSvc      *service.CloudCostService
	router        *restv1.CostAllocationRouter
	routes        []kernel.Route
	catalogBridge CatalogLabelBridge
	lifecycles    []kernel.Lifecycle
}

func newCloudID(prefix string) string {
	raw := make([]byte, 12)
	_, _ = rand.Read(raw)
	return prefix + hex.EncodeToString(raw)
}

func cloudCostConfigFromApp(appCfg *config.AppConfig) (service.CloudCostConfigValues, ports.CloudBillingExportPort) {
	var c config.CostAllocationConfig
	var billingURL string
	if appCfg != nil {
		c = appCfg.CostAllocation
		billingURL = appCfg.AWS.CostExplorerEndpoint
	}
	cfgVals := service.CloudCostConfigValues{
		MaxTrendPoints: c.MaxTrendPoints, DefaultGranularity: c.DefaultGranularity,
		ForecastDefaultDay: c.ForecastDefaultDays, ForecastMaxDays: c.ForecastMaxDays,
		ForecastConfidence: c.ForecastConfidencePct, ForecastBandPct: c.ForecastBandPercent,
		DefaultCurrency: c.DefaultCurrency,
		BudgetLimits: rules.BudgetRuleLimits{
			MaxThresholds: c.MaxThresholdsPerBudget, MaxChannels: c.MaxChannelsPerBudget,
			MinPercent: c.ThresholdMinPercent, MaxPercent: c.ThresholdMaxPercent,
		},
	}
	billing := adapters.NewBillingHTTPAdapter(adapters.BillingHTTPConfig{
		AWSCostExplorerURL: billingURL, Timeout: time.Duration(c.BillingTimeoutSeconds) * time.Second,
		MaxResponseBytes: c.BillingMaxResponseBytes,
	})
	return cfgVals, billing
}

func BuildModule(deps ModuleDeps) *CostAllocationModule {
	repo := adapters.NewPostgresRepositoryAdapter(deps.DB)
	svc := service.NewCostAllocationService(repo)
	handler := restv1.NewCostAllocationHandler(svc)
	router := restv1.NewCostAllocationRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware, deps.OperatorTenantID)
	cfgVals, billing := cloudCostConfigFromApp(deps.Config)
	cloudSvc := service.NewCloudCostService(adapters.NewPostgresCloudCostAdapter(deps.DB), billing, cfgVals, time.Now, newCloudID)
	router.SetCloudHandler(restv1.NewCloudCostHandler(cloudSvc, cfgVals.ForecastDefaultDay, cfgVals.ForecastMaxDays))
	return &CostAllocationModule{svc: svc, cloudSvc: cloudSvc, router: router, routes: router.KernelRoutes(), catalogBridge: deps.CatalogBridge, lifecycles: relayLifecycles(deps.DB, deps.Broker)}
}

func (m *CostAllocationModule) BridgeProvider() CostBridgeProvider {
	return &costBridgeProvider{svc: m.svc}
}

type costBridgeProvider struct {
	svc *service.CostAllocationService
}

func (p *costBridgeProvider) CheckAllocationRunExists(ctx context.Context, runID string) (bool, error) {
	_, err := p.svc.GetRun(ctx, runID)
	var appErr *errors.ApplicationError
	if stderrors.As(err, &appErr) && appErr.StatusCode == http.StatusNotFound {
		return false, nil
	}
	return err == nil, err
}

func (p *costBridgeProvider) ResolveTenantBillingAccount(ctx context.Context, tenantID string) (string, error) {
	return p.svc.ResolveTenantBillingAccount(ctx, tenantID)
}

func (p *costBridgeProvider) UpsertTenantBillingAccount(ctx context.Context, tenantID string, billingAccountID string) error {
	return p.svc.UpsertTenantBillingAccount(ctx, tenantID, billingAccountID)
}

func (m *CostAllocationModule) Name() string {
	return "cost-allocation"
}

func (m *CostAllocationModule) Routes() []kernel.Route {
	return m.routes
}

func (m *CostAllocationModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func (m *CostAllocationModule) EventHandlers() []kernel.EventHandler {
	return nil
}

func (m *CostAllocationModule) Lifecycles() []kernel.Lifecycle {
	return m.lifecycles
}

func (m *CostAllocationModule) Provides() []string {
	return nil
}

func relayLifecycles(pool *sql.DB, broker *messaging.Publisher) []kernel.Lifecycle {
	if pool == nil || broker == nil {
		return nil
	}
	return []kernel.Lifecycle{messaging.NewOutboxRelay(pool, broker, messaging.Outbox{
		Source: "cost-allocation", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
		ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
	})}
}
