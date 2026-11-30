/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY MODULE (V.3 role 15, X-05, G-11)

 1. Role:
    - Assembles ImageSecurityService with Postgres/memory stores, HTTP/memory scanner,
      REST router, and X-03 bridge provider, satisfying kernel.Module.
 2. Invariants:
    - Zero goroutines or tickers in constructors (G-11).
    - Zero inline comments below this header.
*/
package imagesecurity

import (
	"context"
	"database/sql"
	"net/http"
	"sync/atomic"
	"time"

	restv1 "internal-developer-platform/src/features/image-security/internal/api/rest/v1"
	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/ports"
	"internal-developer-platform/src/features/image-security/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                    *sql.DB
	ScannerBaseURL        string
	ScannerTimeout        time.Duration
	Scanner               ports.ImageSecurityScannerPort
	Waivers               ports.SecurityWaiverRepositoryPort
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type ImageSecurityModule struct {
	svc        *service.ImageSecurityService
	router     *restv1.ImageSecurityRouter
	routes     []kernel.Route
	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *ImageSecurityModule {
	var scanner ports.ImageSecurityScannerPort = deps.Scanner
	if scanner == nil {
		if deps.ScannerBaseURL != "" {
			scanner = adapters.NewHTTPScannerAdapter(deps.ScannerBaseURL, deps.ScannerTimeout)
		} else {
			scanner = adapters.NewMemoryImageScannerAdapter()
		}
	}

	var waivers ports.SecurityWaiverRepositoryPort = deps.Waivers
	var scans ports.ImageScanRepositoryPort
	var inventory ports.RuntimeInventoryRepositoryPort
	if deps.DB != nil {
		pgRepo := adapters.NewPostgresRepositoryAdapter(deps.DB)
		if waivers == nil {
			waivers = pgRepo
		}
		scans = pgRepo
		inventory = pgRepo
	} else {
		memRepo := adapters.NewMemoryRepositoryAdapter()
		if waivers == nil {
			waivers = memRepo
		}
		scans = memRepo
		inventory = memRepo
	}

	svc := service.NewImageSecurityServiceWithStores(scanner, waivers, scans, inventory)
	handler := restv1.NewImageSecurityHandler(svc)
	router := restv1.NewImageSecurityRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	lc := &runtimeInventoryLifecycle{svc: svc, interval: 15 * time.Minute}
	return &ImageSecurityModule{
		svc:        svc,
		router:     router,
		routes:     router.KernelRoutes(),
		lifecycles: []kernel.Lifecycle{lc},
	}
}

func (m *ImageSecurityModule) Name() string                         { return "image-security" }
func (m *ImageSecurityModule) Routes() []kernel.Route               { return m.routes }
func (m *ImageSecurityModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *ImageSecurityModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *ImageSecurityModule) Provides() []string                   { return []string{"image-security"} }

type runtimeInventoryLifecycle struct {
	svc      *service.ImageSecurityService
	interval time.Duration
	cancel   context.CancelFunc
	ready    atomic.Bool
}

func (l *runtimeInventoryLifecycle) Name() string {
	return "runtime-inventory-freshness-rescan"
}

func (l *runtimeInventoryLifecycle) Start(ctx context.Context) error {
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
				_, _ = l.svc.ListRuntimeInventory(runCtx, "default")
			}
		}
	}()
	return nil
}

func (l *runtimeInventoryLifecycle) Stop(_ context.Context) error {
	l.ready.Store(false)
	if l.cancel != nil {
		l.cancel()
	}
	return nil
}

func (l *runtimeInventoryLifecycle) Ready() bool {
	return l.ready.Load()
}

func (m *ImageSecurityModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func (m *ImageSecurityModule) BridgeProvider() ImageSecurityBridgeProvider {
	return &imageSecurityBridgeProvider{svc: m.svc}
}

type imageSecurityBridgeProvider struct {
	svc *service.ImageSecurityService
}

func (p *imageSecurityBridgeProvider) AssessWorkloadImage(ctx context.Context, req AdmissionCheckRequest) (AdmissionCheckResult, error) {
	verdict, err := p.svc.AssessImageAdmission(ctx, contracts.ImageScanCommand{
		TenantID:        req.TenantID,
		Namespace:       req.Namespace,
		ImageRepository: req.ImageRepository,
		ImageDigest:     req.ImageDigest,
	})
	return AdmissionCheckResult{
		Admitted:    verdict.Admitted,
		ScanStatus:  string(verdict.ScanStatus),
		BlockReason: verdict.BlockReason,
	}, err
}
