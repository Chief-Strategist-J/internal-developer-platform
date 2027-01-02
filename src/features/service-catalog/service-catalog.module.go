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
	"internal-developer-platform/src/infra/db"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"net/http"
	"time"

	restv1 "internal-developer-platform/src/features/service-catalog/internal/api/rest/v1"
	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/domain/rules"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/queries"
	"internal-developer-platform/src/features/service-catalog/internal/service"
	"internal-developer-platform/src/infra/clients/dns"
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
	CloudCredentials      CloudCredentialBridge
	Gateways              GatewayAttachmentBridge
}

type ServiceCatalogModule struct {
	svc     *service.ServiceCatalogService
	handler *restv1.ServiceCatalogHandler
	router  *restv1.ServiceCatalogRouter
	network *restv1.NetworkDomainHandler
	domains *service.NetworkService
	config  *config.AppConfig

	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *ServiceCatalogModule {
	repo := adapters.NewPostgresServiceCatalogAdapter(deps.DB)
	svc := service.NewServiceCatalogService(repo)
	configureDomainServices(svc, repo, deps)
	handler := restv1.NewServiceCatalogHandler(svc)
	domains := buildNetworkService(svc, repo, deps)
	router := restv1.NewServiceCatalogRouterWithIdempotency(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &ServiceCatalogModule{
		svc:     svc,
		handler: handler,
		router:  router,
		network: restv1.NewNetworkDomainHandler(domains),
		domains: domains,
		config:  deps.Config,

		lifecycles: append(relayLifecycles(deps.DB, deps.Broker), reconcileLifecycles(domains, deps)...),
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

func buildNetworkService(svc *service.ServiceCatalogService, repo *adapters.PostgresServiceCatalogAdapter, deps ModuleDeps) *service.NetworkService {
	return service.NewNetworkService(service.NetworkDeps{
		Core: svc, Domains: repo, Records: repo, Providers: dnsProviders(deps), Gateways: deps.Gateways,
	})
}

func reconcileLifecycles(network *service.NetworkService, deps ModuleDeps) []kernel.Lifecycle {
	if deps.DB == nil || deps.Config == nil || deps.Config.ServiceCatalog.DNS.ReconcileTickSeconds <= 0 {
		return nil
	}
	interval := time.Duration(deps.Config.ServiceCatalog.DNS.ReconcileTickSeconds) * time.Second
	reconcile := lifecycle.NewDNSReconcileLifecycle(network, interval)
	reconcile.SetExclusive(db.NewExclusive(deps.DB, reconcile.Name()))
	return []kernel.Lifecycle{reconcile}
}

func dnsProviders(deps ModuleDeps) map[string]ports.DNSProviderPort {
	if deps.Config == nil || !deps.Config.ServiceCatalog.DNS.Enabled {
		return nil
	}
	cfg := deps.Config.ServiceCatalog.DNS
	settings := func(integration, baseURL string) dns.Settings {
		return dns.Settings{
			Integration: integration, BaseURL: baseURL, Timeout: time.Duration(cfg.RequestTimeoutSeconds) * time.Second,
			MaxResponseBytes: cfg.MaxResponseBytes, MaxRetries: cfg.RetryMaxAttempts,
		}
	}
	return map[string]ports.DNSProviderPort{
		rules.DNSProviderRoute53:  adapters.NewRoute53DNSAdapter(settings("service-catalog-route53-dns", cfg.Route53BaseURL), deps.CloudCredentials),
		rules.DNSProviderCloudDNS: adapters.NewCloudDNSAdapter(settings("service-catalog-clouddns-dns", cfg.CloudDNSBaseURL), deps.CloudCredentials),
	}
}

func (m *ServiceCatalogModule) SetNetworkBridges(credentials CloudCredentialBridge, gateways GatewayAttachmentBridge) {
	m.domains.Providers = dnsProviders(ModuleDeps{Config: m.config, CloudCredentials: credentials})
	m.domains.Gateways = gateways
}

func (m *ServiceCatalogModule) SetAppLookupBridge(b AppLookupBridge) {
	m.svc.SetAppLookup(b)
}

func (m *ServiceCatalogModule) Name() string                         { return "service-catalog" }
func (m *ServiceCatalogModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *ServiceCatalogModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *ServiceCatalogModule) Provides() []string                   { return nil }

func (m *ServiceCatalogModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
		m.router.RegisterNetworkDomainRoutes(mux, m.network)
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

func (p *catalogBridgeProvider) ListOwnedServices(ctx context.Context, tenantID string, owners []string) ([]CatalogServiceSummary, error) {
	found, err := p.svc.ListServicesByOwner(ctx, tenantID, owners)
	out := make([]CatalogServiceSummary, 0, len(found))
	for _, desc := range found {
		out = append(out, CatalogServiceSummary{ID: desc.ID, Name: desc.Name})
	}
	return out, err
}

func (p *catalogBridgeProvider) ReassignServiceOwner(ctx context.Context, tenantID, serviceID string, from []string, to string) error {
	return p.svc.ReassignServiceOwner(ctx, tenantID, serviceID, from, to)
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

func (m *ServiceCatalogModule) EnsureDomainGateway(ctx context.Context, tenantID, domainID, gatewayID string) (string, string, error) {
	key := ports.DomainKey{TenantID: tenantID, DomainID: domainID}
	domain, err := m.domains.Get(ctx, key)
	if err != nil {
		return "", "", err
	}
	if gatewayID == "" {
		gatewayID = domain.GatewayID
	}
	if gatewayID == "" {
		return "", "", sharedErrors.NewConflictError("the domain is not attached to a gateway and no gateway was given")
	}
	if domain.GatewayID != gatewayID {
		_, err = m.domains.AttachGateway(ctx, key, gatewayID)
	}
	return domain.Hostname, gatewayID, err
}

// Host records let another feature use the tenant's DNS settings through a bridge; callers enforce ownership.
func (m *ServiceCatalogModule) hostZone(ctx context.Context, z HostZone) (ports.DNSProviderPort, ports.DNSZone, error) {
	if err := rules.ValidateDNSBinding(z.Provider, z.ZoneRef, z.CloudConnectionID); err != nil {
		return nil, ports.DNSZone{}, err
	}
	settings, err := m.domains.DNSSettings(ctx, z.TenantID)
	if sharedErrors.IsNotFoundError(err) {
		return nil, ports.DNSZone{}, sharedErrors.NewRuleViolationError("DNS_SETTINGS_MISSING", "a platform administrator must set the DNS settings first")
	}
	if err != nil {
		return nil, ports.DNSZone{}, err
	}
	provider := m.domains.Providers[z.Provider]
	if provider == nil {
		return nil, ports.DNSZone{}, sharedErrors.NewDownstreamUnavailableError("this DNS provider is not available")
	}
	return provider, ports.DNSZone{
		TenantID: z.TenantID, Provider: z.Provider, ZoneRef: z.ZoneRef, CloudConnectionID: z.CloudConnectionID,
		Region: settings.Route53SigningRegion, RequestsPerSecond: settings.RequestsPerSecond,
	}, nil
}

func (m *ServiceCatalogModule) HostRecords(ctx context.Context, z HostZone, name string) ([]HostRecord, error) {
	provider, zone, err := m.hostZone(ctx, z)
	if err != nil {
		return nil, err
	}
	records, err := provider.ListRecords(ctx, zone, name)
	out := make([]HostRecord, 0, len(records))
	for _, r := range records {
		out = append(out, HostRecord{Name: r.Name, Type: r.Type, TTL: r.TTL, Values: r.Values})
	}
	return out, err
}

func (m *ServiceCatalogModule) UpsertHostRecord(ctx context.Context, z HostZone, r HostRecord) error {
	provider, zone, err := m.hostZone(ctx, z)
	if err != nil {
		return err
	}
	return provider.UpsertRecord(ctx, zone, catalogContracts.DNSRecord{Name: r.Name, Type: r.Type, TTL: r.TTL, Values: r.Values})
}

func (m *ServiceCatalogModule) DeleteHostRecord(ctx context.Context, z HostZone, r HostRecord) error {
	provider, zone, err := m.hostZone(ctx, z)
	if err != nil {
		return err
	}
	return provider.DeleteRecord(ctx, zone, catalogContracts.DNSRecord{Name: r.Name, Type: r.Type, TTL: r.TTL, Values: r.Values})
}
