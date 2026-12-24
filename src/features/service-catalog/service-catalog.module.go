/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE CATALOG MODULE (V.3 role 15, X-05)

 1. Role:
    - Assembles Postgres catalog adapter, ServiceCatalogService, REST handler, and router.
 2. Invariants:
    - Zero goroutines or tickers in constructors (G-11).
    - Zero comments below this header.
*/
package servicecatalog

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	restv1 "internal-developer-platform/src/features/service-catalog/internal/api/rest/v1"
	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/queries"
	"internal-developer-platform/src/features/service-catalog/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	Broker                *messaging.Publisher
	DB                    *sql.DB
	Config                *config.AppConfig
	AppLookup             AppLookupBridge
	SecretRefVerifier     SecretRefVerifierBridge
	DNSVerifier           ports.DNSVerifierPort
	TLSIssuer             ports.TLSCertIssuerPort
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type ServiceCatalogModule struct {
	svc     *service.ServiceCatalogService
	handler *restv1.ServiceCatalogHandler
	router  *restv1.ServiceCatalogRouter

	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *ServiceCatalogModule {
	repo := adapters.NewPostgresServiceCatalogAdapter(deps.DB)
	svc := service.NewServiceCatalogService(repo)
	configureDomainServices(svc, repo, deps)
	handler := restv1.NewServiceCatalogHandler(svc)
	router := restv1.NewServiceCatalogRouterWithIdempotency(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &ServiceCatalogModule{
		svc:     svc,
		handler: handler,
		router:  router,

		lifecycles: relayLifecycles(deps.DB, deps.Broker),
	}
}

func configureDomainServices(svc *service.ServiceCatalogService, repo *adapters.PostgresServiceCatalogAdapter, deps ModuleDeps) {
	var scCfg config.ServiceCatalogConfig
	if deps.Config != nil {
		scCfg = deps.Config.ServiceCatalog
	}
	dns := deps.DNSVerifier
	if dns == nil {
		dns = adapters.NewNetDNSVerifierAdapter(time.Duration(scCfg.DNSVerifyTimeoutSeconds) * time.Second)
	}
	tls := deps.TLSIssuer
	if tls == nil {
		tls = adapters.NewHTTPTLSCertIssuerAdapter(scCfg.ACMEIssuerURL, time.Duration(scCfg.ACMEIssuerTimeoutSeconds)*time.Second)
	}
	svc.ConfigureDomainDependencies(repo, dns, tls, deps.AppLookup, catalogContracts.DomainParams{
		DNSRecordPrefix: scCfg.DNSRecordPrefix, MaxDomainsPerApp: scCfg.MaxDomainsPerApp,
		CertRenewalWindowDays: scCfg.CertRenewalWindowDays, AsyncOperationPathPrefix: scCfg.AsyncOperationPathPrefix,
	})
	if deps.SecretRefVerifier != nil {
		svc.SetSecretRefVerifier(deps.SecretRefVerifier)
	}
}

func (m *ServiceCatalogModule) SetAppLookupBridge(b AppLookupBridge) {
	m.svc.SetAppLookup(b)
}

func (m *ServiceCatalogModule) Name() string                         { return "service-catalog" }
func (m *ServiceCatalogModule) Routes() []kernel.Route               { return nil }
func (m *ServiceCatalogModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *ServiceCatalogModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *ServiceCatalogModule) Provides() []string                   { return nil }

func (m *ServiceCatalogModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func (m *ServiceCatalogModule) BridgeProvider() CatalogBridgeProvider {
	return &catalogBridgeProvider{svc: m.svc}
}

type catalogBridgeProvider struct {
	svc *service.ServiceCatalogService
}

func (p *catalogBridgeProvider) GetServiceOwner(ctx context.Context, tenantID string, serviceID string) (CatalogServiceSummary, error) {
	desc, err := p.svc.GetService(ctx, tenantID, serviceID)
	if err != nil {
		return CatalogServiceSummary{}, err
	}
	return CatalogServiceSummary{
		ID:     desc.ID,
		Name:   desc.Name,
		Owner:  desc.Owner,
		Status: string(desc.Status),
	}, nil
}

func relayLifecycles(pool *sql.DB, broker *messaging.Publisher) []kernel.Lifecycle {
	if pool == nil || broker == nil {
		return nil
	}
	return []kernel.Lifecycle{messaging.NewOutboxRelay(pool, broker, messaging.Outbox{
		Source: "service-catalog", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
		ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
	})}
}
