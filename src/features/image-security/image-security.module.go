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

	restv1 "internal-developer-platform/src/features/image-security/internal/api/rest/v1"
	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/ports"
	"internal-developer-platform/src/features/image-security/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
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

func BuildModule(deps ModuleDeps) *ImageSecurityModule {
	scannerURL := deps.ScannerBaseURL
	scannerTimeout := deps.ScannerTimeout
	if deps.Config != nil {
		if scannerURL == "" {
			scannerURL = deps.Config.ImageSecurity.SelfHostedScannerURL
		}
		if scannerURL == "" {
			scannerURL = deps.Config.ImageSecurity.ScannerBaseURL
		}
		if scannerTimeout <= 0 && deps.Config.ImageSecurity.ScannerTimeoutSeconds > 0 {
			scannerTimeout = time.Duration(deps.Config.ImageSecurity.ScannerTimeoutSeconds) * time.Second
		}
	}

	scanner := deps.Scanner
	verifier := deps.Verifier
	if scanner == nil {
		if scannerURL != "" {
			httpAdapter := adapters.NewHTTPScannerAdapter(scannerURL, scannerTimeout)
			scanner = httpAdapter
			if verifier == nil {
				verifier = httpAdapter
			}
		} else if deps.Config != nil && strings.EqualFold(deps.Config.Environment, "production") {
			httpAdapter := adapters.NewHTTPScannerAdapter("", scannerTimeout)
			scanner = httpAdapter
			if verifier == nil {
				verifier = httpAdapter
			}
		} else {
			scanner = adapters.NewMemoryImageScannerAdapter()
		}
	}
	if verifier == nil && deps.Config != nil && deps.Config.ImageSecurity.VerifierBaseURL != "" {
		verifier = adapters.NewHTTPScannerAdapter(deps.Config.ImageSecurity.VerifierBaseURL, scannerTimeout)
	}

	waivers := deps.Waivers
	var scans ports.ImageScanRepositoryPort
	var inventory ports.RuntimeInventoryRepositoryPort
	var vexRepo ports.DigestVEXRepositoryPort
	var quarantineRepo ports.DigestQuarantineRepositoryPort
	if deps.DB != nil {
		pgRepo := adapters.NewPostgresRepositoryAdapter(deps.DB)
		if waivers == nil {
			waivers = pgRepo
		}
		scans = pgRepo
		inventory = pgRepo
		vexRepo = pgRepo
		quarantineRepo = pgRepo
	} else {
		memRepo := adapters.NewMemoryRepositoryAdapter()
		if waivers == nil {
			waivers = memRepo
		}
		scans = memRepo
		inventory = memRepo
		vexRepo = memRepo
		quarantineRepo = memRepo
	}

	svc := service.NewImageSecurityServiceWithStores(scanner, waivers, scans, inventory)
	maxExTTL := 30 * 24 * time.Hour
	if deps.Config != nil && deps.Config.ImageSecurity.ExceptionMaxTTLDays > 0 {
		maxExTTL = time.Duration(deps.Config.ImageSecurity.ExceptionMaxTTLDays) * 24 * time.Hour
	}
	svc.SetVEXAndQuarantineStores(vexRepo, quarantineRepo, maxExTTL)
	if verifier != nil {
		svc.SetVerifier(verifier)
	}
	if deps.Config != nil {
		svc.SetProvenancePolicy(deps.Config.ImageSecurity.TrustedBuilders, deps.Config.ImageSecurity.BaseImageRepoAllowlist)
		if deps.Config.ImageSecurity.GCPProjectID != "" || deps.Config.ImageSecurity.GCPContainerAnalysisURL != "" {
			gcpAdapter := adapters.NewGCPArtifactAnalysisAdapter(
				deps.Config.ImageSecurity.GCPContainerAnalysisURL,
				deps.Config.ImageSecurity.GCPProjectID,
				deps.Config.ImageSecurity.GCPBearerToken,
				scannerTimeout,
			)
			svc.SetCloudBackend(gcpAdapter, gcpAdapter, deps.Config.ImageSecurity.ScannerMode)
		} else if deps.Config.ImageSecurity.ScannerMode != "" {
			svc.SetCloudBackend(nil, nil, deps.Config.ImageSecurity.ScannerMode)
		}
	}
	handler := restv1.NewImageSecurityHandler(svc)
	router := restv1.NewImageSecurityRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	maxAge := 24 * time.Hour
	if deps.Config != nil && deps.Config.ImageSecurity.ScanMaxAgeHours > 0 {
		maxAge = time.Duration(deps.Config.ImageSecurity.ScanMaxAgeHours) * time.Hour
	}
	var k8sInv *adapters.K8sRuntimeInventoryAdapter
	if deps.K8sClient != nil {
		k8sInv = adapters.NewK8sRuntimeInventoryAdapter(deps.K8sClient, "idp-cluster")
	}
	lc := &runtimeInventoryLifecycle{svc: svc, k8sInv: k8sInv, interval: 15 * time.Minute, maxAge: maxAge}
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
	go func() {
		ticker := time.NewTicker(l.interval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				if l.k8sInv != nil {
					if podEntries, kErr := l.k8sInv.CollectRunningPodDigests(runCtx); kErr == nil {
						for _, pe := range podEntries {
							_ = l.svc.RecordRuntimeInventory(runCtx, pe)
						}
					}
				}
				entries, err := l.svc.ListRuntimeInventory(runCtx, "default")
				if err != nil {
					continue
				}
				cutoff := time.Now().UTC().Add(-l.maxAge)
				staleCount := 0
				for _, entry := range entries {
					if entry.LastScannedAt.IsZero() || entry.LastScannedAt.Before(cutoff) {
						staleCount++
						_, _ = l.svc.AssessImageAdmission(runCtx, contracts.ImageScanCommand{
							ImageDigest:     entry.ImageDigest,
							ImageRepository: entry.WorkloadName,
							TenantID:        entry.TenantID,
							Namespace:       entry.Namespace,
						})
					}
				}
				observability.SetImageSecurityStaleDigests(staleCount)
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
