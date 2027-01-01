// Package gitopsreconciliation: gitops-reconciliation.module assembles the GitOps module (V.3 role 15, X-05).
//
// Blueprint:
//  1. Constructs Postgres store, ArgoCD client, secret adapter, outbox port, handler, router, and outbox-relay lifecycle.
//  2. Consumes RBAC's task-lease capability via TaskLeaseBridge interface without exposing internal ports (X-03, GO-INT-001).
//
// Invariants:
//   - No raw goroutines or tickers created during BuildModule (G-11).
//   - Never exports internal Service (X-05).
package gitopsreconciliation

import (
	"context"
	"database/sql"
	"internal-developer-platform/src/infra/db"
	"net/http"
	"time"

	restv1 "internal-developer-platform/src/features/gitops-reconciliation/internal/api/rest/v1"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/adapters"
	gitopsLifecycle "internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/ports"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/service"
	argocdClientPkg "internal-developer-platform/src/infra/clients/argocd"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                    *sql.DB
	Config                *config.AppConfig
	ResilienceCfg         resilience.ResilienceConfig
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	TaskLeasePort         TaskLeaseBridge
	Publisher             EventPublisher
	// Both are needed for per-tenant webhook secrets; without them only the default tenant's secret works.
	WebhookSecrets contracts.WebhookSecretStore
	WebhookAudit   contracts.WebhookSecretAudit
}

type taskLeasePortAdapter struct {
	bridge TaskLeaseBridge
}

func (a *taskLeasePortAdapter) EvaluateTaskLease(ctx context.Context, req ports.TaskLeaseRequest) (ports.TaskLeaseResult, error) {
	res, err := a.bridge.EvaluateTaskLease(ctx, TaskLeaseRequest{
		SubjectID:    req.SubjectID,
		TenantID:     req.TenantID,
		TaskType:     req.TaskType,
		LeaseToken:   req.LeaseToken,
		TokenExpired: req.TokenExpired,
		LeaseExpired: req.LeaseExpired,
	})
	return ports.TaskLeaseResult{
		Granted:   res.Granted,
		Reason:    res.Reason,
		Directive: res.Directive,
	}, err
}

type GitOpsModule struct {
	svc        *service.GitOpsReconciliationService
	handler    *restv1.GitOpsReconciliationHandler
	router     *restv1.GitOpsReconciliationRouter
	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *GitOpsModule {
	store := adapters.NewPostgresGitOpsRepositoryAdapter(deps.DB)
	argoClient := wireArgoCDClient(deps)
	svc := service.NewGitOpsReconciliationService(store, argoClient)
	svc.SetSecretAdapter(adapters.NewConfigurableSecretAdapterWithDB(deps.DB))
	svc.SetOutboxPort(adapters.NewPostgresOutboxAdapter(deps.DB))
	svc.SetWebhookInboxPort(store)
	if deps.Config != nil {
		svc.SetWebhookMaxAttempts(deps.Config.SourceControl.WebhookMaxAttempts)
	}
	if deps.TaskLeasePort != nil {
		svc.SetTaskLeasePort(&taskLeasePortAdapter{bridge: deps.TaskLeasePort})
	}
	whCfg, apiCfg := resolveWebhookSettings(deps.Config)
	handler := restv1.NewGitOpsReconciliationHandlerWithConfig(svc, whCfg, apiCfg)
	if deps.DB != nil && deps.WebhookSecrets != nil && deps.WebhookAudit != nil {
		handler.SetWebhookSecrets(service.NewWebhookSecretService(adapters.NewPostgresWebhookSecretAdapter(deps.DB), deps.WebhookSecrets, deps.WebhookAudit))
	}
	router := restv1.NewGitOpsReconciliationRouterWithConfig(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware, apiCfg)
	return &GitOpsModule{svc: svc, handler: handler, router: router, lifecycles: buildGitOpsLifecycles(deps, svc, whCfg)}
}

func resolveWebhookSettings(cfg *config.AppConfig) (contracts.WebhookConfig, config.APIConfig) {
	apiCfg := config.DefaultAPIConfig()
	whCfg := contracts.WebhookConfig{MaxBodyBytes: apiCfg.Limits.MaxBodyBytes}
	if cfg == nil {
		return whCfg, apiCfg
	}
	if cfg.API.Limits.MaxBodyBytes > 0 {
		apiCfg = cfg.API
	}
	whCfg.Secret = cfg.ArgoCD.WebhookSecret
	whCfg.ReplayWindow = time.Duration(cfg.SourceControl.WebhookReplayWindowSeconds) * time.Second
	whCfg.InboxRetention = time.Duration(cfg.SourceControl.InboxRetentionDays) * 24 * time.Hour
	whCfg.PollInterval = time.Duration(cfg.SourceControl.RelayIntervalSeconds) * time.Second
	whCfg.BatchSize = cfg.SourceControl.RelayBatchSize
	return whCfg, apiCfg
}

func buildGitOpsLifecycles(deps ModuleDeps, svc *service.GitOpsReconciliationService, whCfg contracts.WebhookConfig) []kernel.Lifecycle {
	var lcs []kernel.Lifecycle
	if deps.DB != nil && deps.Publisher != nil {
		relay := gitopsLifecycle.NewGitOpsOutboxRelayLifecycle(svc, whCfg.PollInterval, deps.Publisher.Publish)
		relay.SetExclusive(db.NewExclusive(deps.DB, relay.Name()))
		lcs = append(lcs, relay)
	}
	if deps.DB != nil {
		inbox := gitopsLifecycle.NewGitOpsWebhookInboxLifecycle(svc, whCfg.PollInterval, whCfg.BatchSize)
		inbox.SetExclusive(db.NewExclusive(deps.DB, inbox.Name()))
		lcs = append(lcs, inbox)
	}
	return lcs
}

func wireArgoCDClient(deps ModuleDeps) ports.ArgoCDClientPort {
	if deps.Config.ArgoCD.Endpoint != "" && deps.Config.ArgoCD.Token != "" && deps.Config.ArgoCD.TimeoutSeconds > 0 {
		liveArgo := argocdClientPkg.NewArgoCDClient(argocdClientPkg.ArgoCDClientConfig{
			BaseURL:   deps.Config.ArgoCD.Endpoint,
			AuthToken: deps.Config.ArgoCD.Token,
			Timeout:   time.Duration(deps.Config.ArgoCD.TimeoutSeconds) * time.Second,
		}, deps.ResilienceCfg)
		return adapters.NewLiveArgoCDClientAdapter(liveArgo)
	}
	return adapters.NewUnconfiguredArgoCDAdapter()
}

func (m *GitOpsModule) Name() string                         { return "gitops-reconciliation" }
func (m *GitOpsModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *GitOpsModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *GitOpsModule) Provides() []string                   { return nil }

func (m *GitOpsModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func (m *GitOpsModule) BridgeProvider() GitOpsBridgeProvider {
	return &gitopsBridgeProvider{svc: m.svc}
}

type gitopsBridgeProvider struct {
	svc *service.GitOpsReconciliationService
}

func (p *gitopsBridgeProvider) CountTenantReconciliations(ctx context.Context, tenantID string) (int, error) {
	items, err := p.svc.ListReconciliations(ctx, contracts.FilterCriteria{TenantID: tenantID, Limit: 50})
	return len(items), err
}
