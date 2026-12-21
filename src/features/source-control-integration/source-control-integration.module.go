/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION MODULE (V.3 role 15, G-11, X-05)

 1. Role:
    - Assembles Postgres persistence, GitHub safe HTTP client, provider registry, REST router, and background lifecycles into kernel.Module.
 2. Invariants:
    - Lifecycles are returned and never started during BuildModule (G-11).
    - Without an EventPublisher, outbox relay is omitted so events stay safely in source_control_outbox. Zero inline comments below this header.
*/
package sourcecontrolintegration

import (
	"database/sql"
	"internal-developer-platform/src/shared/snapshot"
	"net/http"
	"time"

	restv1 "internal-developer-platform/src/features/source-control-integration/internal/api/rest/v1"
	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/source-control-integration/internal/service"
	githubclient "internal-developer-platform/src/infra/clients/github"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                    *sql.DB
	Config                Config
	Secrets               SecretStore
	Publisher             EventPublisher
	Notifier              ChangeNotifier
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	SnapshotMaxAge        time.Duration
}

type SourceControlModule struct {
	service    SourceControl
	lifecycles []kernel.Lifecycle
	router     *restv1.SourceControlRouter
}

func BuildModule(deps ModuleDeps) (*SourceControlModule, error) {
	if err := deps.Config.Validate(); err != nil {
		return nil, err
	}
	ghClient := githubclient.NewClient(githubClientConfig(deps.Config))
	registry := adapters.NewRegistryAdapter(deps.Config, adapters.NewGitHubAdapter(deps.Config, ghClient))
	svc := service.NewSourceControlService(service.Deps{
		Repo:      adapters.NewPostgresAdapter(deps.DB),
		Providers: registry,
		GitExec:   adapters.NewGitExecAdapter(deps.Config),
		Trees:     adapters.NewTreeCacheAdapter(),
		Secrets:   deps.Secrets,
		Guard:     adapters.NewNetworkGuard(nil, deps.Config.AllowInsecureLoopback),
		Publisher: deps.Publisher,
		Notifier:  deps.Notifier,
		Runtime:   contracts.DefaultRuntime(),
		Config:    deps.Config,

		Snapshots: snapshot.Policy{Store: db.NewSnapshotStore(deps.DB), MaxAge: deps.SnapshotMaxAge},
	})
	router := restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(svc, deps.Config), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &SourceControlModule{
		service:    svc,
		lifecycles: buildLifecycles(deps, svc),
		router:     router,
	}, nil
}

func githubClientConfig(cfg contracts.Config) githubclient.Config {
	return githubclient.Config{
		Timeout:               time.Duration(max(1, cfg.VerifyTimeoutSeconds)) * time.Second,
		MaxResponseBytes:      cfg.MaxResponseBytes,
		MaxDiffBytes:          cfg.MaxDiffBytes,
		RequestsPerSecond:     cfg.RequestsPerSecond,
		AllowInsecureLoopback: cfg.AllowInsecureLoopback,
		RetryMaxAttempts:      cfg.RetryMaxAttempts,
		RetryBaseBackoff:      time.Duration(max(1, cfg.RetryBaseBackoffMillis)) * time.Millisecond,
		RetryMaxBackoff:       time.Duration(max(1, cfg.RetryMaxBackoffSeconds)) * time.Second,
		MaxRetryAfter:         time.Duration(max(1, cfg.MaxRetryAfterSeconds)) * time.Second,
		LogDownload: githubclient.LogDownloadConfig{
			MaxLogBytes:          cfg.MaxLogBytes,
			MaxArchiveBytes:      cfg.MaxLogArchiveBytes,
			MaxArchiveEntries:    cfg.MaxLogArchiveEntries,
			MaxUncompressedBytes: cfg.MaxLogUncompressedBytes,
			AllowedHosts:         cfg.LogDownloadAllowedHosts,
		},
	}
}

func buildLifecycles(deps ModuleDeps, svc *service.SourceControlService) []kernel.Lifecycle {
	var out []kernel.Lifecycle
	if deps.Publisher != nil {
		relay := lifecycle.NewOutboxRelayLifecycle(svc, deps.Config)
		relay.SetExclusive(db.NewExclusive(deps.DB, relay.Name()))
		out = append(out, relay)
	}
	if deps.DB != nil {
		inbox := lifecycle.NewWebhookInboxLifecycle(svc, deps.Config)
		inbox.SetExclusive(db.NewExclusive(deps.DB, inbox.Name()))
		rec := lifecycle.NewReconciliationLifecycle(svc, deps.Config)
		rec.SetExclusive(db.NewExclusive(deps.DB, rec.Name()))
		gitWorker := lifecycle.NewLocalGitWorkerLifecycle(svc, deps.Config)
		gitWorker.SetExclusive(db.NewExclusive(deps.DB, gitWorker.Name()))
		out = append(out, inbox, rec, gitWorker)
	}
	return out
}

func (m *SourceControlModule) Name() string { return contracts.FeatureName }

func (m *SourceControlModule) Routes() []kernel.Route { return m.router.KernelRoutes() }

func (m *SourceControlModule) RegisterRoutes(mux *http.ServeMux) { m.router.RegisterRoutes(mux) }

func (m *SourceControlModule) EventHandlers() []kernel.EventHandler { return nil }

func (m *SourceControlModule) Lifecycles() []kernel.Lifecycle { return m.lifecycles }

func (m *SourceControlModule) Provides() []string { return nil }

func (m *SourceControlModule) SourceControl() SourceControl { return m.service }
