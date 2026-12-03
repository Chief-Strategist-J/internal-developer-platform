/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY INTEGRATION MODULE (V.3 role 15, X-05, G-11)

 1. Role:
    - Wires IdentityService with Postgres/memory stores, HTTP IdP/WIF clients, REST router,
      directory reconciliation lifecycle worker, and X-03 IdentityBridgeProvider.
 2. Invariants:
    - Zero goroutines or tickers in constructors (G-11).
    - Zero inline comments below this header.
*/
package identityintegration

import (
	"context"
	"database/sql"
	"net/http"
	"sync/atomic"
	"time"

	restv1 "internal-developer-platform/src/features/identity-integration/internal/api/rest/v1"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/ports"
	"internal-developer-platform/src/features/identity-integration/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                    *sql.DB
	Config                *config.AppConfig
	DirectoryBaseURL      string
	WIFBaseURL            string
	GitHostBaseURL        string
	BearerToken           string
	ClientTimeout         time.Duration
	OIDC                  ports.OIDCProviderPort
	Directory             ports.DirectoryClientPort
	WIF                   ports.GCPWIFClientPort
	JWKS                  ports.JWKSClientPort
	GitHost               ports.GitHostResolverPort
	DownstreamRevoker     DownstreamRevocationGuard
	Repo                  ports.IdentityRepositoryPort
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type IdentityModule struct {
	svc        *service.IdentityService
	router     *restv1.IdentityRouter
	routes     []kernel.Route
	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *IdentityModule {
	var cfg config.IdentityConfig
	if deps.Config != nil {
		cfg = deps.Config.Identity
	}
	repo := deps.Repo
	if repo == nil {
		if deps.DB != nil {
			repo = adapters.NewPostgresRepositoryAdapter(deps.DB)
		} else {
			repo = adapters.NewMemoryRepositoryAdapter()
		}
	}
	timeout := deps.ClientTimeout
	if timeout <= 0 && cfg.ClientTimeoutSeconds > 0 {
		timeout = time.Duration(cfg.ClientTimeoutSeconds) * time.Second
	}
	httpClients := adapters.NewHTTPIdentityClientsAdapter(deps.DirectoryBaseURL, deps.WIFBaseURL, deps.BearerToken, timeout).
		WithGitHostBaseURL(deps.GitHostBaseURL)
	oidc := deps.OIDC
	if oidc == nil {
		oidc = httpClients
	}
	dir := deps.Directory
	if dir == nil {
		dir = httpClients
	}
	wif := deps.WIF
	if wif == nil {
		wif = httpClients
	}
	jwks := deps.JWKS
	if jwks == nil {
		jwks = httpClients
	}
	gitHost := deps.GitHost
	if gitHost == nil && deps.GitHostBaseURL != "" {
		gitHost = httpClients
	}

	svc := service.NewIdentityService(repo, oidc, dir, wif, cfg)
	svc.SetJWKSAndGitHost(jwks, gitHost)
	if deps.DownstreamRevoker != nil {
		svc.SetDownstreamRevoker(deps.DownstreamRevoker)
	}
	handler := restv1.NewIdentityHandler(svc)
	router := restv1.NewIdentityRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)

	interval := 5 * time.Minute
	if cfg.ReconIntervalSeconds > 0 {
		interval = time.Duration(cfg.ReconIntervalSeconds) * time.Second
	}
	lc := &directoryReconciliationLifecycle{svc: svc, interval: interval}

	return &IdentityModule{
		svc:        svc,
		router:     router,
		routes:     router.KernelRoutes(),
		lifecycles: []kernel.Lifecycle{lc},
	}
}

func (m *IdentityModule) Name() string                         { return "identity-integration" }
func (m *IdentityModule) Routes() []kernel.Route               { return m.routes }
func (m *IdentityModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *IdentityModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *IdentityModule) Provides() []string                   { return []string{"identity-integration"} }

func (m *IdentityModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func (m *IdentityModule) BridgeProvider() IdentityBridgeProvider {
	return &identityBridgeProvider{svc: m.svc}
}

type directoryReconciliationLifecycle struct {
	svc      *service.IdentityService
	interval time.Duration
	cancel   context.CancelFunc
	ready    atomic.Bool
}

func (l *directoryReconciliationLifecycle) Name() string {
	return "directory-reconciliation-sync"
}

func (l *directoryReconciliationLifecycle) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.ready.Store(true)
	go func() {
		ticker := time.NewTicker(l.interval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				_, _ = l.svc.TriggerReconciliation(runCtx, "default", nil)
			}
		}
	}()
	return nil
}

func (l *directoryReconciliationLifecycle) Stop(_ context.Context) error {
	l.ready.Store(false)
	if l.cancel != nil {
		l.cancel()
	}
	return nil
}

func (l *directoryReconciliationLifecycle) Ready() bool {
	return l.ready.Load()
}

type identityBridgeProvider struct {
	svc *service.IdentityService
}

func (p *identityBridgeProvider) VerifyCallerAuthorization(ctx context.Context, req CallerAuthCheckRequest) (CallerAuthCheckResult, error) {
	allowed, reason, err := p.svc.VerifyCallerForOrchestrator(
		ctx,
		req.TenantID,
		req.SessionID,
		req.Environment,
		req.ServiceName,
		req.RepositoryID,
		req.Ref,
		req.AgentID,
		req.DelegatingSubject,
	)
	return CallerAuthCheckResult{Allowed: allowed, DenyReason: reason}, err
}

func (p *identityBridgeProvider) ResolveWorkloadIdentity(ctx context.Context, req WorkloadIdentityRequest) (WorkloadIdentityResult, error) {
	b, err := p.svc.ResolveWorkloadIdentity(ctx, req.TenantID, req.AppName, req.EnvUID)
	if err != nil || b == nil {
		return WorkloadIdentityResult{Bound: false}, err
	}
	return WorkloadIdentityResult{
		Bound:    true,
		K8sSA:    b.K8sSA,
		GCPSA:    b.GCPSA,
		SPIFFEID: b.SPIFFEID,
	}, nil
}
