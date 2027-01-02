// Package rbac: role-based-access-control.module assembles the RBAC feature from injected
// infrastructure and returns its public Module surface (V.3 role 15, X-05).
//
// Blueprint:
//  1. Assembles service, router, authorizer capability, bridge adapter, and lifecycles.
//  2. Provides the kernel authz.Authorizer capability via RBACAuthorizerProvider (X-02).
//  3. Lifecycles (prune-scheduler, streaming-reaper, audit-relay) are returned rather than started here (G-11).
//
// Invariants:
//   - No business logic here — only construction and wiring.
//   - Never exports *service.RBACService (X-05, GO-INT-001).
package rbac

import (
	"context"
	"database/sql"
	"internal-developer-platform/src/infra/db"
	"log"
	"net/http"
	"strings"
	"time"

	restv1 "internal-developer-platform/src/features/role-based-access-control/internal/api/rest/v1"
	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/adapters"
	rbacLifecycle "internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/ports"
	"internal-developer-platform/src/features/role-based-access-control/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type ModuleDeps struct {
	DB                    *sql.DB
	Config                *config.AppConfig
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type rbacBridgeAdapter struct {
	svc *service.RBACService
}

func (a *rbacBridgeAdapter) IssueSessionToken(ctx context.Context, tenantID, subjectID, sessionID string, roles []string, ttlSeconds int) (string, error) {
	names := make([]rbacContracts.RoleName, len(roles))
	for i, role := range roles {
		names[i] = rbacContracts.RoleName(role)
	}
	return a.svc.IssueApprovedToken(ctx, rbacContracts.Subject{ID: subjectID, TenantID: tenantID, Roles: names, JTI: sessionID, ExpiresAt: time.Now().Add(time.Duration(ttlSeconds) * time.Second)})
}

func (a *rbacBridgeAdapter) EvaluateTaskLease(ctx context.Context, req TaskLeaseEvalRequest) (TaskLeaseEvalResult, error) {
	res, err := a.svc.EvaluateTaskLease(ctx, rbacContracts.TaskExecutionLeaseRequest{
		TokenExpired:          req.TokenExpired,
		HasSignedTaskLease:    req.HasSignedTaskLease,
		LeaseExpired:          req.LeaseExpired,
		IsIdempotentBatchStep: req.IsIdempotentBatchStep,
		RefreshSucceeded:      req.RefreshSucceeded,
	})
	return TaskLeaseEvalResult{
		Granted:       res.Granted,
		Reason:        res.Reason,
		Directive:     res.Directive,
		ViolationCode: res.ViolationCode,
	}, err
}

func (a *rbacBridgeAdapter) EvaluateAsyncJobDrift(ctx context.Context, subjectID string, jti string, queueLatency time.Duration) (AsyncJobDriftEvalResult, error) {
	res, err := a.svc.EvaluateAsyncJobDrift(ctx, subjectID, jti, queueLatency, nil)
	return AsyncJobDriftEvalResult{
		Granted:       res.Granted,
		Reason:        res.Reason,
		Directive:     res.Directive,
		ViolationCode: res.ViolationCode,
	}, err
}

func (a *rbacBridgeAdapter) ForceRevokeIdentitySession(ctx context.Context, tenantID, subjectID, sessionID, reason string) error {
	return a.svc.ForceRevokeIdentitySession(ctx, tenantID, subjectID, sessionID, reason)
}

func (a *rbacBridgeAdapter) RevokeSignedOutSessions(ctx context.Context, tenantID, subjectID string, sessionIDs []string, reason string) error {
	return a.svc.RevokeSignedOutSessions(ctx, tenantID, subjectID, sessionIDs, reason)
}

type RBACModule struct {
	svc        *service.RBACService
	authorizer authz.Authorizer
	bridge     RBACBridgeProvider
	handler    *restv1.RBACHandler
	router     *restv1.RBACRouter
	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *RBACModule {
	cfg := deps.Config
	revocationRepo := buildRevocationRepo(cfg)
	rbacAuditOutbox := adapters.NewPostgresRBACAuditOutboxAdapter(deps.DB)
	siemEmitter := adapters.NewHTTPSIEMAlertAdapter(cfg.RBAC.SIEMWebhookURL, cfg.RBAC.SIEMAPIToken)
	svc := buildRBACService(deps, revocationRepo, rbacAuditOutbox, siemEmitter)
	attachSidecarPDP(svc, cfg)
	authorizer := service.NewRBACAuthorizerProvider(svc)
	mw := middleware.NewRBACMiddleware(authorizer).WithServerPolicy(cfg)
	handler := restv1.NewRBACHandler(svc)
	router := restv1.NewRBACRouterWithIdempotency(handler, mw, deps.IdempotencyMiddleware)
	var relayEmitter ports.SIEMAlertEmitterPort
	if strings.TrimSpace(cfg.RBAC.SIEMWebhookURL) != "" {
		relayEmitter = siemEmitter
	} else {
		log.Print("WARN rbac.siem_webhook_url is unset; audit events stay pending in rbac_audit_outbox until SIEM_WEBHOOK_URL is set and the server restarts")
	}
	lifecycles := buildModuleLifecycles(svc, revocationRepo, rbacAuditOutbox, relayEmitter)
	for _, lc := range lifecycles {
		if relay, ok := lc.(*rbacLifecycle.AuditOutboxRelayLifecycle); ok {
			relay.SetExclusive(db.NewExclusive(deps.DB, relay.Name()))
		}
	}
	return &RBACModule{
		svc:        svc,
		authorizer: authorizer,
		bridge:     &rbacBridgeAdapter{svc: svc},
		handler:    handler,
		router:     router,
		lifecycles: lifecycles,
	}
}

func buildRevocationRepo(cfg *config.AppConfig) *adapters.RedisRevocationAdapter {
	timeout := time.Duration(cfg.Redis.TimeoutSeconds) * time.Second
	if len(cfg.Redis.SentinelAddrs) > 0 && cfg.Redis.SentinelMaster != "" {
		return adapters.NewRedisSentinelRevocationAdapter(cfg.Redis.SentinelAddrs, cfg.Redis.SentinelMaster, timeout)
	}
	return adapters.NewRedisRevocationAdapter(cfg.Redis.Address, timeout)
}

func buildRBACService(
	deps ModuleDeps,
	revocationRepo *adapters.RedisRevocationAdapter,
	outbox *adapters.PostgresRBACAuditOutboxAdapter,
	siemEmitter *adapters.HTTPSIEMAlertAdapter,
) *service.RBACService {
	cfg := deps.Config
	rbacPostgres := adapters.NewPostgresRBACAdapter(deps.DB)
	return service.NewRBACServiceWithDeps(service.RBACServiceDeps{
		TokenVerifier:        adapters.NewJWTTokenVerifierAdapter(cfg.Auth.JWTSecret, cfg.Auth.Issuer),
		RevocationStore:      revocationRepo,
		GrantRepo:            rbacPostgres,
		BindingRepo:          rbacPostgres,
		AuditOutbox:          outbox,
		UnitOfWork:           rbacPostgres,
		TicketVerifier:       adapters.NewHTTPBreakGlassTicketAdapter(cfg.RBAC.PagerDutyEndpoint, cfg.RBAC.PagerDutyAPIToken, cfg.RBAC.JiraEndpoint, cfg.RBAC.JiraAPIToken),
		SIEMAlertEmitter:     siemEmitter,
		RoleDefRepo:          rbacPostgres,
		CustomRoles:          rbacPostgres,
		AccessRequests:       rbacPostgres,
		OIDCIntrospector:     adapters.NewHTTPOIDCIntrospectorAdapter(cfg.RBAC.OIDCIntrospectEndpoint, cfg.RBAC.OIDCClientID, cfg.RBAC.OIDCClientSecret),
		ExclusiveClaimRepo:   rbacPostgres,
		FederationHMACSecret: cfg.RBAC.FederationHMACSecret,
		TaskLeaseHMACSecret:  cfg.RBAC.TaskLeaseHMACSecret,
		BootstrapSecret:      cfg.RBAC.BootstrapSecret,
		MaxTokenTTL:          time.Duration(cfg.Auth.MaxTokenTTLSeconds) * time.Second,
		Environment:          cfg.Environment,
		DevStagingMaxQuota:   cfg.RBAC.DevStagingMaxQuota,
		AllowedStartHourUTC:  cfg.RBAC.ABACAllowedStartHour,
		AllowedEndHourUTC:    cfg.RBAC.ABACAllowedEndHour,
	})
}

func attachSidecarPDP(svc *service.RBACService, cfg *config.AppConfig) {
	if cfg.RBAC.SidecarPDPEndpoint == "" {
		return
	}
	sidecarAdapter := adapters.NewHTTPSidecarPDPAdapter(rbacContracts.SidecarPDPConfig{
		Engine:    rbacContracts.SidecarPDPEngine(cfg.RBAC.SidecarPDPEngine),
		Endpoint:  cfg.RBAC.SidecarPDPEndpoint,
		TimeoutMs: cfg.RBAC.SidecarPDPTimeoutMs,
	})
	svc.SetSidecarPDP(sidecarAdapter)
}

func buildModuleLifecycles(
	svc *service.RBACService,
	revocationRepo *adapters.RedisRevocationAdapter,
	outbox *adapters.PostgresRBACAuditOutboxAdapter,
	relayEmitter ports.SIEMAlertEmitterPort,
) []kernel.Lifecycle {
	return []kernel.Lifecycle{
		rbacLifecycle.NewInvalidationListenerLifecycle(revocationRepo, svc.HandleInvalidation),
		rbacLifecycle.NewPruneSchedulerLifecycle(svc, revocationRepo, 24*time.Hour),
		rbacLifecycle.NewStreamingReaperLifecycle(svc, 60*time.Second),
		rbacLifecycle.NewAuditOutboxRelayLifecycle(outbox, relayEmitter, 5*time.Second),
	}
}

func (m *RBACModule) Name() string { return "role-based-access-control" }

func (m *RBACModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func (m *RBACModule) EventHandlers() []kernel.EventHandler { return nil }

func (m *RBACModule) Lifecycles() []kernel.Lifecycle { return m.lifecycles }

func (m *RBACModule) Provides() []string { return []string{"authz"} }

func (m *RBACModule) Authorizer() authz.Authorizer { return m.authorizer }

func (m *RBACModule) BridgeProvider() RBACBridgeProvider { return m.bridge }

func (m *RBACModule) SessionTokenProvider() RBACSessionTokenProvider {
	return &rbacBridgeAdapter{svc: m.svc}
}

func (m *RBACModule) RevocationProvider() RBACRevocationProvider {
	return &rbacBridgeAdapter{svc: m.svc}
}
