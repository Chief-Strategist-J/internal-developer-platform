package chassis

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/XSAM/otelsql"
	_ "github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	ExitSuccess    = 0
	ExitUsage      = 2
	ExitConfig     = 3
	ExitDependency = 4
	ExitRuntime    = 5
	ExitTimeout    = 6
)

const stopFatalListener = "FATAL_LISTENER"

type bootContext struct {
	configPath   string
	validateOnly bool
	command      string
	cmdArgs      []string
	rootCtx      context.Context
	cancel       context.CancelFunc
}

type composedApp[S any] struct {
	config        *config.AppConfig
	db            *sql.DB
	services      S
	tpCancel      func(context.Context) error
	publicServer  *http.Server
	adminServer   *http.Server
	metricsServer *http.Server
}

func Run[S any](spec ServiceSpec[S], args []string, env []string) int {
	logger := observability.GetLogger()
	ctx := context.Background()
	bootCtx, exitCode := preflight(args)
	if exitCode != ExitSuccess {
		return exitCode
	}
	defer bootCtx.cancel()
	if bootCtx.validateOnly {
		return handleValidateOnly(ctx, bootCtx, logger)
	}
	return runServiceLifecycle(ctx, bootCtx, spec, logger)
}

func handleValidateOnly(ctx context.Context, bootCtx *bootContext, logger *observability.Logger) int {
	if _, err := config.LoadConfig(bootCtx.configPath); err != nil {
		logger.Error(ctx, "configuration loading failed", observability.String("error", err.Error()), observability.String("path", bootCtx.configPath))
		return ExitConfig
	}
	logger.Info(ctx, "configuration validation passed successfully", observability.String("status", "valid"))
	return ExitSuccess
}

func runServiceLifecycle[S any](ctx context.Context, bootCtx *bootContext, spec ServiceSpec[S], logger *observability.Logger) int {
	cfg, exitCode := configure(bootCtx, spec, logger, ctx)
	if exitCode != ExitSuccess {
		return exitCode
	}
	app, exitCode := compose(bootCtx.rootCtx, cfg, spec, logger)
	if exitCode != ExitSuccess {
		return exitCode
	}
	if app.tpCancel != nil {
		defer func() { _ = app.tpCancel(context.Background()) }()
	}
	if bootCtx.command != "" && spec.ExecuteCommand != nil {
		if code, handled := spec.ExecuteCommand(bootCtx.rootCtx, bootCtx.command, bootCtx.cmdArgs, app.services); handled {
			return code
		}
	}
	if spec.StartBackgroundWorkers != nil {
		if err := spec.StartBackgroundWorkers(bootCtx.rootCtx, app.services); err != nil {
			logger.Error(ctx, "background worker startup failed", observability.String("error", err.Error()))
			return ExitDependency
		}
	}
	app.publicServer, app.adminServer, app.metricsServer = wireCommand(app, cfg, spec)
	stopReason := runLongLived(bootCtx.rootCtx, app, logger)
	return shutdown(app, logger, stopReason)
}

func preflight(args []string) (*bootContext, int) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		rootCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		return &bootContext{configPath: "config/default.yaml", command: args[0], cmdArgs: args[1:], rootCtx: rootCtx, cancel: cancel}, ExitSuccess
	}
	return parseFlagPreflight(args)
}

func parseFlagPreflight(args []string) (*bootContext, int) {
	fs := flag.NewFlagSet("chassis", flag.ContinueOnError)
	var configPath string
	var validateOnly bool
	fs.StringVar(&configPath, "config", "config/default.yaml", "path to configuration file")
	fs.BoolVar(&validateOnly, "validate-only", false, "validate configuration and exit")
	if err := fs.Parse(args); err != nil {
		return nil, ExitUsage
	}
	rootCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	return &bootContext{configPath: configPath, validateOnly: validateOnly, rootCtx: rootCtx, cancel: cancel}, ExitSuccess
}

func configure[S any](bootCtx *bootContext, spec ServiceSpec[S], logger *observability.Logger, ctx context.Context) (*config.AppConfig, int) {
	cfg, err := config.LoadConfig(bootCtx.configPath)
	if err != nil {
		logger.Error(ctx, "configuration loading failed", observability.String("error", err.Error()), observability.String("path", bootCtx.configPath))
		return nil, ExitConfig
	}
	return cfg, ExitSuccess
}

func compose[S any](ctx context.Context, cfg *config.AppConfig, spec ServiceSpec[S], logger *observability.Logger) (*composedApp[S], int) {
	observability.SetBuildInfo(spec.Identity().Version, config.BuildRevision())
	observability.SetLogsExporter(cfg.Observability.LogsExporter)
	_, tpShutdown, err := observability.InitTracer(spec.Identity().Name, cfg.Observability.OTLPEndpoint)
	if err != nil {
		logger.Error(ctx, "failed to initialize tracer provider", observability.String("error", err.Error()))
		return nil, ExitDependency
	}
	dbConn, exitCode := openOptionalPostgres(ctx, cfg, spec.Needs().Database, logger)
	if exitCode != ExitSuccess {
		return nil, exitCode
	}
	instrument.SetSnapshotHMACKey(cfg.Observability.SnapshotHMACKey)
	deps := Dependencies{Config: cfg, DB: dbConn, Logger: logger, Tracer: observability.GetTracer()}
	services, buildErr := spec.BuildServices(deps)
	if buildErr != nil {
		logger.Error(ctx, "domain services build failed", observability.String("error", buildErr.Error()))
		return nil, ExitDependency
	}
	return &composedApp[S]{config: cfg, db: dbConn, services: services, tpCancel: tpShutdown}, ExitSuccess
}

func isDevChassisEnv(env string) bool {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case "", "dev", "development", "local", "test":
		return true
	}
	return false
}

func openOptionalPostgres(ctx context.Context, cfg *config.AppConfig, needed bool, logger *observability.Logger) (*sql.DB, int) {
	if !needed {
		return nil, ExitSuccess
	}
	requireDB := !isDevChassisEnv(cfg.Environment)
	if cfg.Database.URL == "" || strings.Contains(cfg.Database.URL, "memory") {
		if requireDB {
			logger.Error(ctx, "database URL required in non-dev environment")
			return nil, ExitDependency
		}
		return nil, ExitSuccess
	}
	return openLivePostgresPool(ctx, cfg, requireDB, logger)
}

func openLivePostgresPool(ctx context.Context, cfg *config.AppConfig, requireDB bool, logger *observability.Logger) (*sql.DB, int) {
	dbConn, openErr := otelsql.Open("postgres", cfg.Database.URL,
		otelsql.WithAttributes(attribute.String("db.system", "postgresql")),
		otelsql.WithSpanOptions(otelsql.SpanOptions{OmitConnResetSession: true, OmitRows: true}))
	if openErr != nil {
		logger.Error(ctx, "failed to open database connection pool", observability.String("error", openErr.Error()))
		return nil, ExitDependency
	}
	dbConn.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	dbConn.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	dbConn.SetConnMaxLifetime(time.Duration(cfg.Database.ConnMaxLifetimeMinutes) * time.Minute)
	if pingErr := dbConn.Ping(); pingErr != nil {
		_ = dbConn.Close()
		if requireDB {
			logger.Error(ctx, "database ping failed in non-dev environment; refusing fallback", observability.String("error", pingErr.Error()))
			return nil, ExitDependency
		}
		logger.Warn(ctx, "database ping failed; soft dependency fallback active", observability.String("error", pingErr.Error()))
		return nil, ExitSuccess
	}
	lockConn, lockErr := otelsql.Open("postgres", cfg.Database.URL,
		otelsql.WithAttributes(attribute.String("db.system", "postgresql")),
		otelsql.WithSpanOptions(otelsql.SpanOptions{OmitConnResetSession: true, OmitRows: true}))
	if lockErr != nil {
		_ = dbConn.Close()
		logger.Error(ctx, "failed to open database lock pool", observability.String("error", lockErr.Error()))
		return nil, ExitDependency
	}
	lockConn.SetConnMaxLifetime(time.Duration(cfg.Database.ConnMaxLifetimeMinutes) * time.Minute)
	db.SetLockPool(lockConn)
	logger.Info(ctx, "connected to live postgres database pool", observability.Int("max_open_conns", cfg.Database.MaxOpenConns))
	return dbConn, ExitSuccess
}

func wireCommand[S any](app *composedApp[S], cfg *config.AppConfig, spec ServiceSpec[S]) (*http.Server, *http.Server, *http.Server) {
	metricsHandler := observability.MetricsHandler()
	adminMux := http.NewServeMux()
	if spec.RegisterAdminRoutes != nil {
		spec.RegisterAdminRoutes(adminMux, app.services)
	}
	adminMux.Handle("/metrics", metricsHandler)
	metricsMux := http.NewServeMux()
	metricsMux.Handle("/metrics", metricsHandler)
	publicMux := http.NewServeMux()
	if spec.RegisterApiRoutes != nil {
		spec.RegisterApiRoutes(publicMux, app.services)
	}
	wrapped := middleware.Recover(observability.IngressTelemetryMiddleware(middleware.ContractChain(cfg.API, middleware.ProblemUnmatched(publicMux, observability.Routed(publicMux)))))
	adminWrapped := middleware.Recover(observability.IngressTelemetryMiddleware(adminMux))
	ht := time.Duration(cfg.Server.HeaderTimeoutSeconds) * time.Second
	it := time.Duration(cfg.Server.IdleTimeoutSeconds) * time.Second
	wt := ht + time.Duration(max(cfg.API.Deadlines.DefaultSeconds, cfg.API.Deadlines.ReadSeconds, cfg.API.Deadlines.WriteSeconds, cfg.API.Deadlines.WebhookSeconds))*time.Second
	return &http.Server{Addr: cfg.PublicBindAddress(), Handler: wrapped, ReadTimeout: ht, WriteTimeout: wt, IdleTimeout: it},
		&http.Server{Addr: cfg.AdminBindAddress(), Handler: adminWrapped, ReadTimeout: ht, WriteTimeout: ht},
		&http.Server{Addr: cfg.MetricsBindAddress(), Handler: metricsMux, ReadTimeout: ht, WriteTimeout: ht}
}

func startServerListener(ctx context.Context, srv *http.Server, name string, fatalChan chan<- error) {
	instrument.Launch(ctx, func(_ context.Context) {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fatalChan <- fmt.Errorf("%s listener failed: %w", name, err)
		}
	})
}

func runLongLived[S any](rootCtx context.Context, app *composedApp[S], logger *observability.Logger) string {
	fatalChan := make(chan error, 3)
	startServerListener(rootCtx, app.adminServer, "admin", fatalChan)
	startServerListener(rootCtx, app.metricsServer, "metrics", fatalChan)
	startServerListener(rootCtx, app.publicServer, "public", fatalChan)
	logger.Info(rootCtx, "chassis servers running",
		observability.String("public_addr", app.config.PublicBindAddress()),
		observability.String("admin_addr", app.config.AdminBindAddress()),
		observability.String("metrics_addr", app.config.MetricsBindAddress()),
	)
	select {
	case <-rootCtx.Done():
		return "SIGTERM/SIGINT"
	case err := <-fatalChan:
		logger.Error(rootCtx, "listener fatal error", observability.String("error", err.Error()))
		return stopFatalListener
	}
}

func drainServer(ctx context.Context, shutdownCtx context.Context, srv *http.Server, name string, logger *observability.Logger) bool {
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error(ctx, name+" server graceful drain failed", observability.String("error", err.Error()))
		return true
	}
	return false
}

func shutdown[S any](app *composedApp[S], logger *observability.Logger, stopReason string) int {
	ctx := context.Background()
	logger.Info(ctx, "beginning graceful shutdown", observability.String("reason", stopReason))
	defer func() {
		if err := db.CloseLockPool(); err != nil {
			logger.Warn(ctx, "database lock pool did not close", observability.String("error", err.Error()))
		}
	}()
	drainTimeout := time.Duration(app.config.Server.ShutdownDeadlineSeconds) * time.Second
	shutdownCtx, cancel := context.WithTimeout(context.Background(), drainTimeout)
	defer cancel()
	hasError := drainServer(ctx, shutdownCtx, app.publicServer, "public", logger) ||
		drainServer(ctx, shutdownCtx, app.adminServer, "admin", logger) ||
		drainServer(ctx, shutdownCtx, app.metricsServer, "metrics", logger)
	if hasError {
		return ExitTimeout
	}
	if stopReason == stopFatalListener {
		return ExitRuntime
	}
	logger.Info(ctx, "graceful shutdown completed successfully", observability.Int("exit_code", ExitSuccess))
	return ExitSuccess
}
