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
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	restv1 "internal-developer-platform/src/features/image-security/internal/api/rest/v1"
	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/ports"
	"internal-developer-platform/src/features/image-security/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
	"k8s.io/client-go/kubernetes"
)

type ModuleDeps struct {
	DB                    *sql.DB
	Config                *config.AppConfig
	K8sClient             kubernetes.Interface
	ScannerBaseURL        string
	ScannerTimeout        time.Duration
	Scanner               ports.ImageSecurityScannerPort
	Verifier              ports.AttestationVerifierPort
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

type imageStoreSet struct {
	waivers    ports.SecurityWaiverRepositoryPort
	scans      ports.ImageScanRepositoryPort
	inventory  ports.RuntimeInventoryRepositoryPort
	vex        ports.DigestVEXRepositoryPort
	quarantine ports.DigestQuarantineRepositoryPort
}

func BuildModule(deps ModuleDeps) *ImageSecurityModule {
	scannerTimeout := resolveScannerTimeout(deps)
	scanner, verifier := resolveScannerPair(deps, scannerTimeout)
	stores := wireImageStores(deps)
	svc := service.NewImageSecurityServiceWithStores(scanner, stores.waivers, stores.scans, stores.inventory)
	configureImageService(svc, deps, verifier, stores, scannerTimeout)
	router := restv1.NewImageSecurityRouter(restv1.NewImageSecurityHandler(svc), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	var k8sInv *adapters.K8sRuntimeInventoryAdapter
	if deps.K8sClient != nil {
		k8sInv = adapters.NewK8sRuntimeInventoryAdapter(deps.K8sClient, "idp-cluster")
	}
	lc := &runtimeInventoryLifecycle{svc: svc, k8sInv: k8sInv, interval: 15 * time.Minute, maxAge: resolveScanMaxAge(deps)}
	return &ImageSecurityModule{svc: svc, router: router, routes: router.KernelRoutes(), lifecycles: []kernel.Lifecycle{lc}}
}

func resolveScannerTimeout(deps ModuleDeps) time.Duration {
	if deps.ScannerTimeout <= 0 && deps.Config != nil && deps.Config.ImageSecurity.ScannerTimeoutSeconds > 0 {
		return time.Duration(deps.Config.ImageSecurity.ScannerTimeoutSeconds) * time.Second
	}
	return deps.ScannerTimeout
}

func resolveScanMaxAge(deps ModuleDeps) time.Duration {
	if deps.Config != nil && deps.Config.ImageSecurity.ScanMaxAgeHours > 0 {
		return time.Duration(deps.Config.ImageSecurity.ScanMaxAgeHours) * time.Hour
	}
	return 24 * time.Hour
}

func resolveScannerPair(deps ModuleDeps, timeout time.Duration) (ports.ImageSecurityScannerPort, ports.AttestationVerifierPort) {
	scannerURL := deps.ScannerBaseURL
	if deps.Config != nil && scannerURL == "" {
		scannerURL = deps.Config.ImageSecurity.SelfHostedScannerURL
		if scannerURL == "" {
			scannerURL = deps.Config.ImageSecurity.ScannerBaseURL
		}
	}
	scanner, verifier := deps.Scanner, deps.Verifier
	if scanner == nil {
		if scannerURL != "" || (deps.Config != nil && strings.EqualFold(deps.Config.Environment, "production")) {
			httpAdapter := adapters.NewHTTPScannerAdapter(scannerURL, timeout)
			scanner = httpAdapter
			if verifier == nil {
				verifier = httpAdapter
			}
		} else {
			scanner = adapters.NewMemoryImageScannerAdapter()
		}
	}
	if verifier == nil && deps.Config != nil && deps.Config.ImageSecurity.VerifierBaseURL != "" {
		verifier = adapters.NewHTTPScannerAdapter(deps.Config.ImageSecurity.VerifierBaseURL, timeout)
	}
	return scanner, verifier
}

func wireImageStores(deps ModuleDeps) imageStoreSet {
	waivers := deps.Waivers
	if deps.DB != nil {
		pgRepo := adapters.NewPostgresRepositoryAdapter(deps.DB)
		if waivers == nil {
			waivers = pgRepo
		}
		return imageStoreSet{waivers: waivers, scans: pgRepo, inventory: pgRepo, vex: pgRepo, quarantine: pgRepo}
	}
	memRepo := adapters.NewMemoryRepositoryAdapter()
	if waivers == nil {
		waivers = memRepo
	}
	return imageStoreSet{waivers: waivers, scans: memRepo, inventory: memRepo, vex: memRepo, quarantine: memRepo}
}

func configureImageService(svc *service.ImageSecurityService, deps ModuleDeps, verifier ports.AttestationVerifierPort, stores imageStoreSet, timeout time.Duration) {
	maxExTTL := 30 * 24 * time.Hour
	if deps.Config != nil && deps.Config.ImageSecurity.ExceptionMaxTTLDays > 0 {
		maxExTTL = time.Duration(deps.Config.ImageSecurity.ExceptionMaxTTLDays) * 24 * time.Hour
	}
	svc.SetVEXAndQuarantineStores(stores.vex, stores.quarantine, maxExTTL)
	if verifier != nil {
		svc.SetVerifier(verifier)
	}
	if deps.Config != nil {
		svc.SetProvenancePolicy(deps.Config.ImageSecurity.TrustedBuilders, deps.Config.ImageSecurity.BaseImageRepoAllowlist)
		if deps.Config.ImageSecurity.GCPProjectID != "" || deps.Config.ImageSecurity.GCPContainerAnalysisURL != "" {
			gcp := adapters.NewGCPArtifactAnalysisAdapter(deps.Config.ImageSecurity.GCPContainerAnalysisURL, deps.Config.ImageSecurity.GCPProjectID, deps.Config.ImageSecurity.GCPBearerToken, timeout)
			svc.SetCloudBackend(gcp, gcp, deps.Config.ImageSecurity.ScannerMode)
		} else if deps.Config.ImageSecurity.ScannerMode != "" {
			svc.SetCloudBackend(nil, nil, deps.Config.ImageSecurity.ScannerMode)
		}
	}
}

func (m *ImageSecurityModule) Name() string                         { return "image-security" }
func (m *ImageSecurityModule) Routes() []kernel.Route               { return m.routes }
func (m *ImageSecurityModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *ImageSecurityModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *ImageSecurityModule) Provides() []string                   { return []string{"image-security"} }

type runtimeInventoryLifecycle struct {
	svc      *service.ImageSecurityService
	k8sInv   *adapters.K8sRuntimeInventoryAdapter
	interval time.Duration
	maxAge   time.Duration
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
	instrument.Launch(runCtx, func(loopCtx context.Context) {
		ticker := time.NewTicker(l.interval)
		defer ticker.Stop()
		for {
			select {
			case <-loopCtx.Done():
				return
			case <-ticker.C:
				l.rescanTick(loopCtx)
			}
		}
	})
	return nil
}

func (l *runtimeInventoryLifecycle) rescanTick(runCtx context.Context) {
	_ = instrument.Span(runCtx, "image-security.lifecycle.runtime_inventory.tick", func(iterCtx context.Context) error {
		return l.executeRescanTick(iterCtx)
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "lifecycle"))
}

func (l *runtimeInventoryLifecycle) executeRescanTick(runCtx context.Context) error {
	if l.k8sInv != nil {
		if podEntries, kErr := l.k8sInv.CollectRunningPodDigests(runCtx); kErr == nil {
			for _, pe := range podEntries {
				_ = l.svc.RecordRuntimeInventory(runCtx, pe)
			}
		}
	}
	entries, err := l.svc.ListRuntimeInventory(runCtx, "default")
	if err != nil {
		return err
	}
	cutoff := time.Now().UTC().Add(-l.maxAge)
	staleCount := 0
	for _, entry := range entries {
		if entry.LastScannedAt.IsZero() || entry.LastScannedAt.Before(cutoff) {
			staleCount++
			_, _ = l.svc.AssessImageAdmission(runCtx, contracts.ImageScanCommand{
				ImageDigest: entry.ImageDigest, ImageRepository: entry.WorkloadName,
				TenantID: entry.TenantID, Namespace: entry.Namespace,
			})
		}
	}
	observability.SetImageSecurityStaleDigests(staleCount)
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
