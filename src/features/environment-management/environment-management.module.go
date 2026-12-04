/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT MODULE (V.3 role 15, X-05, G-11)

 1. Role:
    - Assembles EnvironmentManagementService and EnvironmentRegistryService with Postgres/memory
      repositories, GCP/ControlPlane HTTP/memory adapters, preview-reaper Lifecycle, and REST router.
 2. Invariants:
    - Zero goroutines or tickers in constructors (G-11); zero inline comments below this header.
*/
package environmentmanagement

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	restv1 "internal-developer-platform/src/features/environment-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                     *sql.DB
	Config                 *config.AppConfig
	ResourceManagerBaseURL string
	ServiceUsageBaseURL    string
	CloudBillingBaseURL    string
	GCPBearerToken         string
	HTTPTimeout            time.Duration
	Provisioner            ports.GCPProjectProvisionerPort
	ControlPlane           ports.ControlPlanePort
	RBACMiddleware         *middleware.RBACMiddleware
	IdempotencyMiddleware  *middleware.IdempotencyMiddleware
}

type EnvironmentManagementModule struct {
	svc        *service.EnvironmentManagementService
	regSvc     *service.EnvironmentRegistryService
	router     *restv1.EnvironmentManagementRouter
	routes     []kernel.Route
	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *EnvironmentManagementModule {
	repo, regRepo := buildRepositories(deps.DB)
	provisioner := buildProvisioner(deps)
	cp := buildControlPlane(deps)
	settings := buildSettings(deps.Config)
	svc := service.NewEnvironmentManagementServiceWithClock(repo, provisioner, adapters.SystemClock{})
	regSvc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, settings)
	handler := restv1.NewEnvironmentManagementHandler(svc)
	regHandler := restv1.NewEnvironmentRegistryHandler(regSvc)
	router := restv1.NewEnvironmentManagementRouter(handler, regHandler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	lc := lifecycle.NewPreviewReaperLifecycle(regSvc, time.Duration(settings.ReaperIntervalSeconds)*time.Second)
	lc.SetDriftInterval(time.Duration(settings.DriftIntervalSeconds) * time.Second)
	return &EnvironmentManagementModule{
		svc:        svc,
		regSvc:     regSvc,
		router:     router,
		routes:     router.KernelRoutes(),
		lifecycles: []kernel.Lifecycle{lc},
	}
}

func buildRepositories(db *sql.DB) (ports.ProjectRepositoryPort, ports.EnvironmentRegistryRepositoryPort) {
	if db != nil {
		return adapters.NewPostgresRepositoryAdapter(db), adapters.NewPostgresRegistryAdapter(db)
	}
	return adapters.NewMemoryRepositoryAdapter(), adapters.NewMemoryRegistryAdapter()
}

func buildProvisioner(deps ModuleDeps) ports.GCPProjectProvisionerPort {
	if deps.Provisioner != nil {
		return deps.Provisioner
	}
	rm, su, cb, tok, timeout := resolveGCPEndpoints(deps)
	if rm != "" || su != "" || cb != "" {
		return adapters.NewGCPHTTPProvisionerAdapter(rm, su, cb, tok, timeout)
	}
	return adapters.NewMemoryProjectProvisionerAdapter()
}

func resolveGCPEndpoints(deps ModuleDeps) (string, string, string, string, time.Duration) {
	rm, su, cb, tok, timeout := deps.ResourceManagerBaseURL, deps.ServiceUsageBaseURL, deps.CloudBillingBaseURL, deps.GCPBearerToken, deps.HTTPTimeout
	if deps.Config != nil {
		em := deps.Config.EnvironmentManagement
		if rm == "" {
			rm = em.ResourceManagerBaseURL
		}
		if su == "" {
			su = em.ServiceUsageBaseURL
		}
		if cb == "" {
			cb = em.CloudBillingBaseURL
		}
		if tok == "" {
			tok = em.BearerToken
		}
		if timeout <= 0 && em.ClientTimeoutSeconds > 0 {
			timeout = time.Duration(em.ClientTimeoutSeconds) * time.Second
		}
	}
	return rm, su, cb, tok, timeout
}

func buildControlPlane(deps ModuleDeps) ports.ControlPlanePort {
	if deps.ControlPlane != nil {
		return deps.ControlPlane
	}
	if deps.Config != nil {
		em := deps.Config.EnvironmentManagement
		return adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
			STSBaseURL:             em.STSBaseURL,
			IAMCredentialsURL:      em.IAMCredentialsBaseURL,
			OrgPolicyBaseURL:       em.OrgPolicyBaseURL,
			AccessContextBaseURL:   em.AccessContextBaseURL,
			ResourceManagerBaseURL: em.ResourceManagerBaseURL,
			CloudBillingBaseURL:    em.CloudBillingBaseURL,
			PAMBaseURL:             em.PAMBaseURL,
			GitHostBaseURL:         em.GitHostBaseURL,
			CIRunnerBaseURL:        em.CIRunnerBaseURL,
			BearerToken:            em.BearerToken,
			Timeout:                time.Duration(em.ClientTimeoutSeconds) * time.Second,
		})
	}
	return adapters.NewMemoryControlPlaneAdapter()
}

func buildSettings(cfg *config.AppConfig) contracts.RegistrySettings {
	s := contracts.DefaultRegistrySettings()
	if cfg == nil {
		return s
	}
	em := cfg.EnvironmentManagement
	overrideInt64(&s.JITMaxSeconds, em.JITMaxSeconds)
	overrideInt64(&s.PromoSoakSeconds, em.PromoSoakSeconds)
	overrideInt64(&s.ReaperIntervalSeconds, em.ReaperIntervalSeconds)
	overrideInt64(&s.DriftIntervalSeconds, em.DriftIntervalSeconds)
	overrideInt64(&s.FlowWarnSeconds, em.FlowWarnSeconds)
	overrideInt64(&s.PerimeterSoakSeconds, em.PerimeterSoakSeconds)
	overrideInt64(&s.EmergencyReviewSeconds, em.EmergencyReviewSeconds)
	if em.TenantDefaultQuota > 0 {
		s.TenantDefaultQuota = em.TenantDefaultQuota
	}
	return s
}

func overrideInt64(dst *int64, val int) {
	if val > 0 {
		*dst = int64(val)
	}
}

func (m *EnvironmentManagementModule) Name() string                         { return "environment-management" }
func (m *EnvironmentManagementModule) Routes() []kernel.Route               { return m.routes }
func (m *EnvironmentManagementModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *EnvironmentManagementModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *EnvironmentManagementModule) Provides() []string                   { return nil }

func (m *EnvironmentManagementModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func (m *EnvironmentManagementModule) BridgeProvider() EnvironmentBridgeProvider {
	return &environmentBridgeProvider{svc: m.svc}
}

type environmentBridgeProvider struct {
	svc *service.EnvironmentManagementService
}

func (p *environmentBridgeProvider) CountTenantProjects(ctx context.Context, tenantID string) (int, error) {
	projects, err := p.svc.ListProjects(ctx, tenantID)
	return len(projects), err
}
