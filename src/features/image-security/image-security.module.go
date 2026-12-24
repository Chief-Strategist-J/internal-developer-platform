/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY MODULE (V.3 role 15, X-05, G-11)

 1. Role:
    - Assembles ImageSecurityService with Postgres stores, HTTP scanner,
    REST router, and X-03 bridge provider, satisfying kernel.Module.
 2. Invariants:
    - Zero goroutines or tickers in constructors (G-11).
    - Zero inline comments below this header.
*/
package imagesecurity

import (
	"context"
	"database/sql"
	infradb "internal-developer-platform/src/infra/db"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	restv1 "internal-developer-platform/src/features/image-security/internal/api/rest/v1"
	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/ports"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/queries"
	"internal-developer-platform/src/features/image-security/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
	"k8s.io/client-go/kubernetes"
)

type ModuleDeps struct {
	Broker                *messaging.Publisher
	DB                    *sql.DB
	Config                *config.AppConfig
	K8sClient             kubernetes.Interface
	ScannerBaseURL        string
	ScannerTimeout        time.Duration
	Scanner               ports.ImageSecurityScannerPort
	Verifier              ports.AttestationVerifierPort
	Waivers               ports.SecurityWaiverRepositoryPort
	RegistrySecrets       RegistrySecretsBridge
	RegistryUsage         RegistryUsageBridge
	OCIRegistry           ports.OCIRegistryPort
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type ImageSecurityModule struct {
	reportOnly bool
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
	registries ports.RegistryRepositoryPort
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
	lc := &runtimeInventoryLifecycle{svc: svc, k8sInv: k8sInv, interval: 15 * time.Minute, maxAge: resolveScanMaxAge(deps),
		exclusive: infradb.NewExclusive(deps.DB, "image-security.runtime-inventory-rescan")}
	reportOnly := deps.Config != nil && deps.Config.ImageSecurity.Enforcement == enforcementReport
	return &ImageSecurityModule{reportOnly: reportOnly, svc: svc, router: router, routes: router.KernelRoutes(), lifecycles: append(relayLifecycles(deps.DB, deps.Broker), lc)}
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
	if scanner == nil && deps.Config != nil && deps.Config.ImageSecurity.TrivyBinary != "" {
		scanner = adapters.NewTrivyScannerAdapter(deps.Config.ImageSecurity.TrivyBinary, scannerURL, timeout)
	}
	if scanner == nil {
		httpAdapter := adapters.NewHTTPScannerAdapter(scannerURL, timeout)
		scanner = httpAdapter
		if verifier == nil {
			verifier = httpAdapter
		}
	}
	if verifier == nil && deps.Config != nil && deps.Config.ImageSecurity.VerifierBaseURL != "" {
		verifier = adapters.NewHTTPScannerAdapter(deps.Config.ImageSecurity.VerifierBaseURL, timeout)
	}
	return scanner, verifier
}

func wireImageStores(deps ModuleDeps) imageStoreSet {
	waivers := deps.Waivers
	pgRepo := adapters.NewPostgresRepositoryAdapter(deps.DB)
	if waivers == nil {
		waivers = pgRepo
	}
	return imageStoreSet{waivers: waivers, scans: pgRepo, inventory: pgRepo, vex: pgRepo, quarantine: pgRepo, registries: pgRepo}
}

func configureImageService(svc *service.ImageSecurityService, deps ModuleDeps, verifier ports.AttestationVerifierPort, stores imageStoreSet, timeout time.Duration) {
	maxExTTL := 30 * 24 * time.Hour
	if deps.Config != nil && deps.Config.ImageSecurity.ExceptionMaxTTLDays > 0 {
		maxExTTL = time.Duration(deps.Config.ImageSecurity.ExceptionMaxTTLDays) * 24 * time.Hour
	}
	svc.SetVEXAndQuarantineStores(stores.vex, stores.quarantine, maxExTTL)
	configureRegistryDeps(svc, deps, stores)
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
	svc       *service.ImageSecurityService
	k8sInv    *adapters.K8sRuntimeInventoryAdapter
	interval  time.Duration
	maxAge    time.Duration
	cancel    context.CancelFunc
	ready     atomic.Bool
	exclusive infradb.Exclusive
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
	_ = instrument.LinkedRootSpan(runCtx, "image-security.lifecycle.runtime-inventory-freshness-rescan.run", nil, func(iterCtx context.Context) error {
		var err error
		l.exclusive.Run(iterCtx, func(lockedCtx context.Context) { err = l.executeRescanTick(lockedCtx) })
		return err
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "lifecycle"))
}

func (l *runtimeInventoryLifecycle) executeRescanTick(runCtx context.Context) error {
	l.recordRunningPods(runCtx)
	entries, err := l.svc.ListAllRuntimeInventory(runCtx)
	if err != nil {
		return err
	}
	cutoff := time.Now().UTC().Add(-l.maxAge)
	staleCount := 0
	for _, entry := range entries {
		if entry.LastScannedAt.IsZero() || entry.LastScannedAt.Before(cutoff) {
			staleCount++
			if _, err := l.svc.AssessImageAdmission(runCtx, contracts.ImageScanCommand{
				ImageDigest: entry.ImageDigest, ImageRepository: entry.WorkloadName,
				TenantID: entry.TenantID, Namespace: entry.Namespace,
			}); err != nil {
				warnRescan(runCtx, "scan", entry.TenantID, err)
			}
		}
	}
	observability.SetImageSecurityStaleDigests(staleCount)
	return nil
}

func (l *runtimeInventoryLifecycle) recordRunningPods(runCtx context.Context) {
	if l.k8sInv != nil {
		podEntries, kErr := l.k8sInv.CollectRunningPodDigests(runCtx)
		if kErr != nil {
			warnRescan(runCtx, "collect", "", kErr)
		}
		for _, pe := range podEntries {
			if err := l.svc.RecordRuntimeInventory(runCtx, pe); err != nil {
				warnRescan(runCtx, "record", pe.TenantID, err)
			}
		}
	}
}

func warnRescan(ctx context.Context, step, tenantID string, err error) {
	service.RecordRecovered(ctx, step, err)
	observability.GetLogger().Warn(ctx, "runtime inventory rescan failed", observability.String("step", step),
		observability.String("tenant.id", tenantID), observability.String("error", err.Error()))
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
	return &imageSecurityBridgeProvider{svc: m.svc, reportOnly: m.reportOnly}
}

func (m *ImageSecurityModule) RegistryLookup() RegistryLookupProvider {
	return &registryLookupBridge{svc: m.svc}
}

func (m *ImageSecurityModule) SetRegistryUsageBridge(usage RegistryUsageBridge) {
	var adapted ports.RegistryUsagePort
	if usage != nil {
		adapted = usage
	}
	m.svc.SetRegistryUsage(adapted)
}

func configureRegistryDeps(svc *service.ImageSecurityService, deps ModuleDeps, stores imageStoreSet) {
	var regCfg config.ImageSecurityRegistryConfig
	if deps.Config != nil {
		regCfg = deps.Config.ImageSecurity.Registry
	}
	oci := deps.OCIRegistry
	if oci == nil {
		oci = adapters.NewOCIHTTPRegistryAdapter(time.Duration(regCfg.RegistryTestTimeoutSeconds)*time.Second, regCfg.RegistryMaxResponseBytes)
	}
	var secBridge ports.RegistrySecretsPort
	if deps.RegistrySecrets != nil {
		secBridge = &secretsBridgeAdapter{b: deps.RegistrySecrets}
	}
	var usageBridge ports.RegistryUsagePort
	if deps.RegistryUsage != nil {
		usageBridge = deps.RegistryUsage
	}
	svc.ConfigureRegistryDependencies(stores.registries, oci, secBridge, usageBridge, regCfg)
}

type secretsBridgeAdapter struct{ b RegistrySecretsBridge }

func (s *secretsBridgeAdapter) StoreRegistrySecret(ctx context.Context, tenantID, registryID string, creds ports.RegistrySecretPayload) (string, error) {
	return s.b.StoreRegistrySecret(ctx, tenantID, registryID, RegistrySecretPayload{Username: creds.Username, Secret: creds.Secret})
}

func (s *secretsBridgeAdapter) ReadRegistrySecret(ctx context.Context, tenantID, credentialRef string) (ports.RegistrySecretPayload, error) {
	out, err := s.b.ReadRegistrySecret(ctx, tenantID, credentialRef)
	return ports.RegistrySecretPayload{Username: out.Username, Secret: out.Secret}, err
}

func (s *secretsBridgeAdapter) DeleteRegistrySecret(ctx context.Context, tenantID, credentialRef string) error {
	return s.b.DeleteRegistrySecret(ctx, tenantID, credentialRef)
}

type registryLookupBridge struct{ svc *service.ImageSecurityService }

func (r *registryLookupBridge) GetRegistrySummary(ctx context.Context, tenantID, registryID string) (RegistrySummary, error) {
	reg, err := r.svc.GetRegistry(ctx, tenantID, registryID)
	if err != nil {
		return RegistrySummary{}, err
	}
	return RegistrySummary{ID: reg.ID, Name: reg.Name, URL: reg.URL, Status: string(reg.Status)}, nil
}

const enforcementReport = "report"

type imageSecurityBridgeProvider struct {
	svc        *service.ImageSecurityService
	reportOnly bool
}

func (p *imageSecurityBridgeProvider) AssessWorkloadImage(ctx context.Context, req AdmissionCheckRequest) (AdmissionCheckResult, error) {
	verdict, err := p.svc.AssessImageAdmission(ctx, contracts.ImageScanCommand{
		TenantID:        req.TenantID,
		Namespace:       req.Namespace,
		ImageRepository: req.ImageRepository,
		ImageDigest:     req.ImageDigest,
	})
	if p.reportOnly && (err != nil || !verdict.Admitted) {
		verdict, err = reportOnlyVerdict(ctx, req, verdict, err), nil
	}
	return AdmissionCheckResult{
		Admitted:    verdict.Admitted,
		ScanStatus:  string(verdict.ScanStatus),
		BlockReason: verdict.BlockReason,
		Violations:  verdict.SlotViolations,
		Findings:    toAdmissionFindings(verdict.Findings),
	}, err
}

func reportOnlyVerdict(ctx context.Context, req AdmissionCheckRequest, verdict contracts.ImageAdmissionVerdict, cause error) contracts.ImageAdmissionVerdict {
	reason := verdict.BlockReason
	if cause != nil && reason == "" {
		reason = cause.Error()
	}
	if cause != nil {
		service.RecordRecovered(ctx, "report_only_admission", cause)
	}
	slog.WarnContext(ctx, "image admitted in report-only mode", "repository", req.ImageRepository, "digest", req.ImageDigest, "reason", reason)
	verdict.Admitted, verdict.BlockReason = true, reason
	return verdict
}

func toAdmissionFindings(in []contracts.AdmissionFinding) []AdmissionFinding {
	out := make([]AdmissionFinding, 0, len(in))
	for _, f := range in {
		out = append(out, AdmissionFinding{ID: f.ID, Package: f.Package, InstalledVersion: f.InstalledVersion, FixedVersion: f.FixedVersion, Severity: f.Severity, HasFix: f.HasFix})
	}
	return out
}

func relayLifecycles(pool *sql.DB, broker *messaging.Publisher) []kernel.Lifecycle {
	if pool == nil || broker == nil {
		return nil
	}
	return []kernel.Lifecycle{messaging.NewOutboxRelay(pool, broker, messaging.Outbox{
		Source: "image-security", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
		ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
	})}
}
