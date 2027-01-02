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
	"internal-developer-platform/src/infra/db"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	restv1 "internal-developer-platform/src/features/identity-integration/internal/api/rest/v1"
	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/ports"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/queries"
	"internal-developer-platform/src/features/identity-integration/internal/service"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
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
	Broker                *messaging.Publisher
	SessionTokens         ports.SessionTokenPort
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	Secrets               ports.SecretStorePort
}

type IdentityModule struct {
	svc        *service.IdentityService
	router     *restv1.IdentityRouter
	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *IdentityModule {
	cfg := resolveIdentityConfig(deps)
	svc := buildIdentityService(deps, cfg)
	handler := restv1.NewIdentityHandler(svc)
	router := restv1.NewIdentityRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	interval := 5 * time.Minute
	if cfg.ReconIntervalSeconds > 0 {
		interval = time.Duration(cfg.ReconIntervalSeconds) * time.Second
	}
	lc := &directoryReconciliationLifecycle{
		svc:        svc,
		interval:   interval,
		configured: deps.Directory != nil || strings.TrimSpace(deps.DirectoryBaseURL) != "",
	}
	lc.exclusive = db.NewExclusive(deps.DB, lc.Name())
	due := &offboardingLifecycle{svc: svc, interval: interval}
	due.exclusive = db.NewExclusive(deps.DB, due.Name())
	lifecycles := append([]kernel.Lifecycle{lc, due}, identityRelayLifecycles(deps.DB, deps.Broker)...)
	return &IdentityModule{
		svc:    svc,
		router: router,

		lifecycles: lifecycles,
	}
}

func resolveIdentityConfig(deps ModuleDeps) config.IdentityConfig {
	if deps.Config != nil {
		return deps.Config.Identity
	}
	return config.IdentityConfig{}
}

func resolveIdentityRepo(deps ModuleDeps) ports.IdentityRepositoryPort {
	if deps.Repo != nil {
		return deps.Repo
	}
	return adapters.NewPostgresRepositoryAdapter(deps.DB)
}

func toIdentityServiceConfig(cfg config.IdentityConfig) contracts.ServiceConfig {
	return contracts.ServiceConfig{
		UserTokenTTLSeconds:   cfg.UserTokenTTLSeconds,
		CITokenTTLSeconds:     cfg.CITokenTTLSeconds,
		SessionMaxSeconds:     cfg.SessionMaxSeconds,
		StepUpMaxAgeSeconds:   cfg.StepUpMaxAgeSeconds,
		ClockSkewSeconds:      cfg.ClockSkewSeconds,
		JWKSMinRefreshSeconds: cfg.JWKSMinRefreshSeconds,
		ReconMinRatio:         cfg.ReconMinRatio,
		IdentityProjectID:     cfg.IdentityProjectID,
		AllowDeployWithoutID:  cfg.AllowDeployWithoutID,
	}
}

func buildIdentityService(deps ModuleDeps, cfg config.IdentityConfig) *service.IdentityService {
	oidc, dir, wif, jwks, gitHost := resolveIdentityHTTPClients(deps, cfg)
	svc := service.NewIdentityService(resolveIdentityRepo(deps), oidc, dir, wif, toIdentityServiceConfig(cfg)).WithClock(time.Now)
	svc.SetJWKSAndGitHost(jwks, gitHost)
	svc.SetSessionTokens(deps.SessionTokens)
	timeout := deps.ClientTimeout
	if timeout <= 0 {
		timeout = time.Duration(cfg.ClientTimeoutSeconds) * time.Second
	}
	svc.SetMemberAdmin(adapters.NewKeycloakAdminAdapter(timeout, cfg.HTTPAllowedPrivateCIDRs, resilience.DefaultResilienceConfig()), deps.Secrets)
	if deps.DownstreamRevoker != nil {
		svc.SetDownstreamRevoker(deps.DownstreamRevoker)
	}
	return svc
}

func resolveIdentityHTTPClients(
	deps ModuleDeps,
	cfg config.IdentityConfig,
) (ports.OIDCProviderPort, ports.DirectoryClientPort, ports.GCPWIFClientPort, ports.JWKSClientPort, ports.GitHostResolverPort) {
	timeout := deps.ClientTimeout
	if timeout <= 0 && cfg.ClientTimeoutSeconds > 0 {
		timeout = time.Duration(cfg.ClientTimeoutSeconds) * time.Second
	}
	hc := adapters.NewHTTPIdentityClientsAdapter(deps.DirectoryBaseURL, deps.WIFBaseURL, deps.BearerToken, timeout).
		WithGitHostBaseURL(deps.GitHostBaseURL).
		WithIssuerPrivateCIDRs(cfg.HTTPAllowedPrivateCIDRs)
	oidc, dir, wif, jwks, gitHost := deps.OIDC, deps.Directory, deps.WIF, deps.JWKS, deps.GitHost
	if oidc == nil {
		oidc = hc
	}
	if dir == nil {
		dir = hc
	}
	if wif == nil {
		wif = hc
	}
	if jwks == nil {
		jwks = hc
	}
	if gitHost == nil && deps.GitHostBaseURL != "" {
		gitHost = hc
	}
	return oidc, dir, wif, jwks, gitHost
}

func (m *IdentityModule) Name() string                         { return "identity-integration" }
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
	exclusive  db.Exclusive
	svc        *service.IdentityService
	interval   time.Duration
	configured bool
	cancel     context.CancelFunc
	ready      atomic.Bool
}

func (l *directoryReconciliationLifecycle) Name() string {
	return "directory-reconciliation-sync"
}

func (l *directoryReconciliationLifecycle) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.ready.Store(true)
	instrument.Launch(runCtx, func(loopCtx context.Context) {
		l.runReconcileLoop(loopCtx)
	})
	return nil
}

func (l *directoryReconciliationLifecycle) runReconcileLoop(loopCtx context.Context) {
	if !l.configured {
		instrument.Log(loopCtx, observability.LogLevelInfo, "directory reconciliation auto-sync idle; directory client unconfigured")
		<-loopCtx.Done()
		return
	}
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	for {
		select {
		case <-loopCtx.Done():
			return
		case <-ticker.C:
			l.exclusive.Run(loopCtx, l.runReconcileTick)
		}
	}
}

func (l *directoryReconciliationLifecycle) runReconcileTick(loopCtx context.Context) {
	if spanErr := instrument.LinkedRootSpan(loopCtx, "identity.lifecycle.reconcile.run", nil, func(iterCtx context.Context) error {
		_, recErr := l.svc.TriggerReconciliation(iterCtx, "default", nil)
		if recErr != nil {
			instrument.Log(iterCtx, observability.LogLevelError, "directory reconciliation run failed",
				observability.String("error", recErr.Error()),
			)
			return recErr
		}
		return nil
	}, attribute.String("app.feature", "identity-integration"), attribute.String("app.role", "lifecycle")); spanErr != nil {
		instrument.Log(loopCtx, observability.LogLevelWarn, "directory reconciliation iteration ended with error",
			observability.String("error", spanErr.Error()),
		)
	}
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
	allowed, reason, err := p.svc.VerifyCallerForOrchestrator(ctx, contracts.CallerVerificationRequest{
		TenantID:          req.TenantID,
		SessionID:         req.SessionID,
		Environment:       req.Environment,
		ServiceName:       req.ServiceName,
		RepositoryID:      req.RepositoryID,
		Ref:               req.Ref,
		AgentID:           req.AgentID,
		DelegatingSubject: req.DelegatingSubject,
	})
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

func identityRelayLifecycles(pool *sql.DB, broker *messaging.Publisher) []kernel.Lifecycle {
	if pool == nil || broker == nil {
		return nil
	}
	return []kernel.Lifecycle{messaging.NewOutboxRelay(pool, broker, messaging.Outbox{
		Source: "identity-integration", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
		ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
	})}
}

type DirectoryMember struct {
	UserID      string
	Subject     string
	DisplayName string
	Email       string
}

func directoryMembers(users []contracts.IdentityUser) []DirectoryMember {
	out := make([]DirectoryMember, 0, len(users))
	for _, u := range users {
		out = append(out, DirectoryMember{UserID: u.ID, Subject: u.Subject, DisplayName: u.DisplayName, Email: u.Email})
	}
	return out
}

func (m *IdentityModule) ActiveMembers(ctx context.Context, tenantID, cursor string, limit int) ([]DirectoryMember, error) {
	users, err := m.svc.ListActiveUsersPage(ctx, tenantID, cursor, limit)
	return directoryMembers(users), err
}

func (m *IdentityModule) ActiveMembersBySubject(ctx context.Context, tenantID string, subjects []string) ([]DirectoryMember, error) {
	users, err := m.svc.ListActiveUsersBySubject(ctx, tenantID, subjects)
	return directoryMembers(users), err
}

func (m *IdentityModule) SetOwnershipSource(source OwnershipSource) { m.svc.SetOwnership(source) }

type offboardingLifecycle struct {
	exclusive db.Exclusive
	svc       *service.IdentityService
	interval  time.Duration
	cancel    context.CancelFunc
	ready     atomic.Bool
}

func (l *offboardingLifecycle) Name() string { return "identity-offboarding-due" }

func (l *offboardingLifecycle) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.ready.Store(true)
	instrument.Launch(runCtx, l.run)
	return nil
}

func (l *offboardingLifecycle) run(ctx context.Context) {
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.exclusive.Run(ctx, l.tick)
		}
	}
}

func (l *offboardingLifecycle) tick(ctx context.Context) {
	if err := instrument.LinkedRootSpan(ctx, "identity.lifecycle.offboarding.run", nil, l.svc.RunDueOffboardings,
		attribute.String("app.feature", "identity-integration"), attribute.String("app.role", "lifecycle")); err != nil {
		instrument.Log(ctx, observability.LogLevelError, "scheduled offboarding run failed", observability.String("error", err.Error()))
	}
}

func (l *offboardingLifecycle) Stop(_ context.Context) error {
	l.ready.Store(false)
	if l.cancel != nil {
		l.cancel()
	}
	return nil
}

func (l *offboardingLifecycle) Ready() bool { return l.ready.Load() }
