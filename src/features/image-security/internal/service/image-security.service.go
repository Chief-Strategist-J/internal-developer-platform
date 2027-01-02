/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY SERVICE (V.3 role 07, OB v4.0)

 1. Role:
    - Coordinates vulnerability/SBOM scanning, active waiver lookup, policy evaluation,
    durable scan ledger persistence, and runtime digest inventory tracking.
 2. Invariants:
    - Every public method is wrapped in instrument.SpanResult/Span (OB-10, D1 service layer).
    - Schema validation is a dedicated child span with validation.result event (OB-40).
    - Machine state transition emits state.transition event (OB-40).
    - Fail-closed on scanner errors when vulnerabilities are not pre-supplied.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	stderrors "errors"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/domain/machines"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type ImageSecurityService struct {
	scanner         ports.ImageSecurityScannerPort
	verifier        ports.AttestationVerifierPort
	cloudScanner    ports.ImageSecurityScannerPort
	cloudVerifier   ports.AttestationVerifierPort
	activeMode      string
	waivers         ports.SecurityWaiverRepositoryPort
	scans           ports.ImageScanRepositoryPort
	inventory       ports.RuntimeInventoryRepositoryPort
	vex             ports.DigestVEXRepositoryPort
	quarantines     ports.DigestQuarantineRepositoryPort
	regRepo         ports.RegistryRepositoryPort
	ociRegistry     ports.OCIRegistryPort
	regSecrets      ports.RegistrySecretsPort
	regUsage        ports.RegistryUsagePort
	regCfg          config.ImageSecurityRegistryConfig
	trustedBuilders []string
	repoAllowlist   []string
	maxExceptionTTL time.Duration
}

type BackendStatusReport struct {
	ActiveMode           string `json:"activeMode"`
	SelfHostedConfigured bool   `json:"selfHostedConfigured"`
	CloudGCPConfigured   bool   `json:"cloudGcpConfigured"`
}

func (s *ImageSecurityService) SetCloudBackend(scanner ports.ImageSecurityScannerPort, verifier ports.AttestationVerifierPort, activeMode string) {
	s.cloudScanner = scanner
	s.cloudVerifier = verifier
	if activeMode != "" {
		s.activeMode = activeMode
	}
}

func (s *ImageSecurityService) BackendStatus() BackendStatusReport {
	mode := s.activeMode
	if mode == "" {
		mode = "self-hosted"
	}
	return BackendStatusReport{
		ActiveMode:           mode,
		SelfHostedConfigured: s.scanner != nil,
		CloudGCPConfigured:   s.cloudScanner != nil,
	}
}

func (s *ImageSecurityService) SetVerifier(verifier ports.AttestationVerifierPort) {
	s.verifier = verifier
}

func (s *ImageSecurityService) SetProvenancePolicy(trustedBuilders, repoAllowlist []string) {
	s.trustedBuilders = trustedBuilders
	s.repoAllowlist = repoAllowlist
}

func (s *ImageSecurityService) SetVEXAndQuarantineStores(vex ports.DigestVEXRepositoryPort, quarantines ports.DigestQuarantineRepositoryPort, maxExceptionTTL time.Duration) {
	s.vex = vex
	s.quarantines = quarantines
	s.maxExceptionTTL = maxExceptionTTL
}

func NewImageSecurityService(scanner ports.ImageSecurityScannerPort, waivers ports.SecurityWaiverRepositoryPort) *ImageSecurityService {
	return &ImageSecurityService{
		scanner: scanner,
		waivers: waivers,
	}
}

func NewImageSecurityServiceWithStores(
	scanner ports.ImageSecurityScannerPort,
	waivers ports.SecurityWaiverRepositoryPort,
	scans ports.ImageScanRepositoryPort,
	inventory ports.RuntimeInventoryRepositoryPort,
) *ImageSecurityService {
	return &ImageSecurityService{
		scanner:   scanner,
		waivers:   waivers,
		scans:     scans,
		inventory: inventory,
	}
}

func newID(prefix string) string {
	b := make([]byte, 13)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

const (
	cloudBackendBlockReason     = "GCP Artifact Analysis backend not configured (fail-closed)"
	quarantineCheckFailedReason = "digest quarantine status unavailable (fail-closed)"
	scanRecordFailedReason      = "scan record could not be saved (fail-closed)"
	cloudBackendMissingMessage  = "GCP Artifact Analysis scan cannot run: set image_security.gcp_project_id and image_security.gcp_container_analysis_url (and image_security.gcp_bearer_token for authentication); the scan stays blocked so no image is admitted without a vulnerability result"
)

func (s *ImageSecurityService) AssessImageAdmissionWithMode(ctx context.Context, cmd contracts.ImageScanCommand, mode string) (contracts.ImageAdmissionVerdict, error) {
	if mode == "gcp-artifact-analysis" {
		if s.cloudScanner == nil {
			return contracts.ImageAdmissionVerdict{
				Admitted:    false,
				ScanStatus:  contracts.ScanStatusBlocked,
				BlockReason: cloudBackendBlockReason,
			}, errors.NewDownstreamUnavailableError(cloudBackendMissingMessage)
		}
		scoped := *s
		scoped.scanner = s.cloudScanner
		scoped.verifier = s.cloudVerifier
		return scoped.AssessImageAdmission(ctx, cmd)
	}
	return s.AssessImageAdmission(ctx, cmd)
}

func (s *ImageSecurityService) AssessImageAdmission(ctx context.Context, cmd contracts.ImageScanCommand) (contracts.ImageAdmissionVerdict, error) {
	return instrument.SpanResult(ctx, "image-security.service.assess_admission", func(ctx context.Context) (contracts.ImageAdmissionVerdict, error) {
		instrument.SetAttrs(ctx, attribute.String("app.feature", "image-security"), attribute.String("app.role", "service"), attribute.String("image.digest", cmd.ImageDigest), attribute.String("namespace", cmd.Namespace))
		if schErr := validateWithSpan(ctx, cmd); schErr != nil {
			return contracts.ImageAdmissionVerdict{}, schErr
		}
		if v, blocked, qErr := s.checkDigestQuarantined(ctx, cmd.TenantID, cmd.ImageDigest); blocked {
			return v, qErr
		}
		enriched, gateVerdict, gateErr := s.enrichCommandForAdmission(ctx, cmd)
		if gateErr != nil || !gateVerdict.Admitted && gateVerdict.ScanStatus == contracts.ScanStatusBlocked {
			return gateVerdict, gateErr
		}
		return s.evaluateAndPersistVerdict(ctx, enriched)
	})
}

func (s *ImageSecurityService) checkDigestQuarantined(ctx context.Context, tenantID, digest string) (contracts.ImageAdmissionVerdict, bool, error) {
	if s.quarantines == nil {
		return contracts.ImageAdmissionVerdict{}, false, nil
	}
	q, qReason, qErr := s.quarantines.IsDigestQuarantined(ctx, tenantID, digest)
	if qErr != nil {
		instrument.Log(ctx, observability.LogLevelError, quarantineCheckFailedReason, observability.String("error", qErr.Error()))
		return contracts.ImageAdmissionVerdict{ScanStatus: contracts.ScanStatusBlocked, BlockReason: quarantineCheckFailedReason}, true, contracts.WithCause(errors.NewDownstreamUnavailableError(quarantineCheckFailedReason), qErr)
	}
	if q {
		observability.IncImageSecurityQuarantined()
		return contracts.ImageAdmissionVerdict{ScanStatus: contracts.ScanStatusBlocked, BlockReason: "RB-I1 digest quarantined: " + qReason, HighestPriority: contracts.PriorityPrio0}, true, nil
	}
	return contracts.ImageAdmissionVerdict{}, false, nil
}

func (s *ImageSecurityService) enrichCommandForAdmission(ctx context.Context, cmd contracts.ImageScanCommand) (contracts.ImageScanCommand, contracts.ImageAdmissionVerdict, error) {
	var err error
	if cmd, err = s.scanCommandIfEmpty(ctx, cmd); err != nil {
		return cmd, contracts.ImageAdmissionVerdict{ScanStatus: contracts.ScanStatusBlocked, BlockReason: "image NOT scanned, scanner unavailable (fail-closed): " + err.Error()}, err
	}
	if v, ok := s.verifyAttestationForCommand(ctx, cmd); !ok {
		return cmd, v, nil
	}
	cmd = s.applyWaiversAndVEX(ctx, cmd)
	return cmd, contracts.ImageAdmissionVerdict{Admitted: true}, nil
}

func (s *ImageSecurityService) scanCommandIfEmpty(ctx context.Context, cmd contracts.ImageScanCommand) (contracts.ImageScanCommand, error) {
	if s.scanner == nil || len(cmd.Vulnerabilities) > 0 {
		return cmd, nil
	}
	cves, secrets, err := s.scanner.ScanImage(ctx, cmd.ImageRepository, cmd.ImageDigest)
	if err != nil {
		return cmd, err
	}
	cmd.Vulnerabilities, cmd.SecretsFound = cves, secrets
	if cmd.SBOM == nil {
		if sbom, sbomErr := s.scanner.GetSBOMAttestation(ctx, cmd.ImageDigest); sbomErr == nil {
			cmd.SBOM = sbom
		} else {
			RecordRecovered(ctx, "get_sbom", sbomErr)
		}
	}
	return cmd, nil
}

func (s *ImageSecurityService) verifyAttestationForCommand(ctx context.Context, cmd contracts.ImageScanCommand) (contracts.ImageAdmissionVerdict, bool) {
	if s.verifier == nil || cmd.Provenance != nil {
		return contracts.ImageAdmissionVerdict{}, true
	}
	attRes, attErr := s.verifier.VerifyImageAttestation(ctx, cmd.ImageRepository, cmd.ImageDigest)
	if attErr == nil && attRes.Verified {
		return contracts.ImageAdmissionVerdict{}, true
	}
	reason := "attestation verification failed (fail-closed)"
	if attErr != nil {
		RecordRecovered(ctx, "verify_attestation", attErr)
		reason = "attestation verifier unavailable (fail-closed): " + attErr.Error()
	} else if attRes.Reason != "" {
		reason = "attestation verification failed: " + attRes.Reason
	}
	return contracts.ImageAdmissionVerdict{ScanStatus: contracts.ScanStatusBlocked, BlockReason: reason}, false
}

func (s *ImageSecurityService) applyWaiversAndVEX(ctx context.Context, cmd contracts.ImageScanCommand) contracts.ImageScanCommand {
	if s.waivers != nil && cmd.ActiveWaiver == nil {
		for _, v := range cmd.Vulnerabilities {
			w, wErr := s.waivers.GetActiveWaiver(ctx, cmd.TenantID, cmd.ImageDigest, v.CVEID)
			if wErr != nil {
				RecordRecovered(ctx, "get_waiver", wErr)
			} else if w != nil {
				cmd.ActiveWaiver = w
				break
			}
		}
	}
	if s.vex != nil && len(cmd.VEXStatements) == 0 {
		vexList, vexErr := s.vex.ListActiveVEXByDigest(ctx, cmd.TenantID, cmd.ImageDigest)
		if vexErr != nil {
			RecordRecovered(ctx, "list_vex", vexErr)
		} else if len(vexList) > 0 {
			cmd.VEXStatements = vexList
		}
	}
	if len(cmd.TrustedBuilders) == 0 && len(s.trustedBuilders) > 0 {
		cmd.TrustedBuilders = s.trustedBuilders
	}
	if len(cmd.RepoAllowlist) == 0 && len(s.repoAllowlist) > 0 {
		cmd.RepoAllowlist = s.repoAllowlist
	}
	return cmd
}

func (s *ImageSecurityService) evaluateAndPersistVerdict(ctx context.Context, cmd contracts.ImageScanCommand) (contracts.ImageAdmissionVerdict, error) {
	verdict, wfErr := runImageSecurityWorkflow(ctx, cmd, time.Now().UTC())
	if wfErr != nil {
		return contracts.ImageAdmissionVerdict{}, wfErr
	}
	verdict.Findings = admissionFindings(cmd.Vulnerabilities)
	recordOpenVulnMetrics(verdict)
	emitScanTransitionEvents(ctx, verdict.Admitted)
	if s.scans != nil {
		if err := s.scans.SaveScanRecord(ctx, storedScanFromVerdict(cmd, verdict)); err != nil {
			instrument.Log(ctx, observability.LogLevelError, scanRecordFailedReason, observability.String("error", err.Error()))
			verdict.Admitted, verdict.ScanStatus, verdict.BlockReason = false, contracts.ScanStatusBlocked, scanRecordFailedReason
			return verdict, contracts.WithCause(errors.NewDownstreamUnavailableError(scanRecordFailedReason), err)
		}
	}
	return verdict, nil
}

func admissionFindings(vulns []contracts.VulnerabilityItem) []contracts.AdmissionFinding {
	out := make([]contracts.AdmissionFinding, 0, len(vulns))
	for _, v := range vulns {
		out = append(out, contracts.AdmissionFinding{
			ID: v.CVEID, Package: v.PackageName, InstalledVersion: v.InstalledVer,
			FixedVersion: v.FixedVersion, Severity: string(v.Severity), HasFix: v.HasFix,
		})
	}
	return out
}

func recordOpenVulnMetrics(v contracts.ImageAdmissionVerdict) {
	observability.RecordImageSecurityOpenVulns("PRIO_0", v.Prio0Count)
	observability.RecordImageSecurityOpenVulns("PRIO_1", v.Prio1Count)
	observability.RecordImageSecurityOpenVulns("PRIO_2", v.Prio2Count)
	observability.RecordImageSecurityOpenVulns("PRIO_U", v.PrioUCount)
}

func emitScanTransitionEvents(ctx context.Context, admitted bool) {
	toState, err := machines.TransitionScanState(contracts.ScanStatusPending, machines.EventStartScan)
	if err != nil {
		RecordRecovered(ctx, "state_transition", err)
		return
	}
	instrument.AddEvent(ctx, "state.transition", attribute.String("from", string(contracts.ScanStatusPending)), attribute.String("to", string(toState)), attribute.String("event", string(machines.EventStartScan)))
	ev := machines.EventScanFail
	if admitted {
		ev = machines.EventScanPass
	}
	finalState, err := machines.TransitionScanState(contracts.ScanStatusScanning, ev)
	if err != nil {
		RecordRecovered(ctx, "state_transition", err)
		return
	}
	instrument.AddEvent(ctx, "state.transition", attribute.String("from", string(contracts.ScanStatusScanning)), attribute.String("to", string(finalState)), attribute.String("event", string(ev)))
}

func storedScanFromVerdict(cmd contracts.ImageScanCommand, v contracts.ImageAdmissionVerdict) contracts.StoredScanRecord {
	return contracts.StoredScanRecord{
		ID: newID("scan"), PublicID: newID("iscan"), TenantID: cmd.TenantID, Namespace: cmd.Namespace,
		ImageRepository: cmd.ImageRepository, ImageDigest: cmd.ImageDigest, Status: v.ScanStatus,
		Admitted: v.Admitted, BlockReason: v.BlockReason, HighestPriority: v.HighestPriority,
		Prio0Count: v.Prio0Count, Prio1Count: v.Prio1Count, Prio2Count: v.Prio2Count, PrioUCount: v.PrioUCount,
		SecretsCount: v.SecretsCount, HasValidSBOM: v.HasValidSBOM, WaiverApplied: v.WaiverApplied, CreatedAt: time.Now().UTC(),
	}
}

func RecordRecovered(ctx context.Context, step string, err error) {
	attrs := []attribute.KeyValue{attribute.String("step", step)}
	var origin interface{ OriginSpanID() string }
	if stderrors.As(err, &origin) {
		attrs = append(attrs, attribute.String("app.error.origin_span_id", origin.OriginSpanID()))
	}
	instrument.AddEvent(ctx, "error.recovered", attrs...)
}

func validateWithSpan(ctx context.Context, cmd contracts.ImageScanCommand) error {
	return instrument.Span(ctx, "image-security.schema.validate", func(ctx context.Context) error {
		err := contracts.ValidateImageScanCommand(cmd)
		if err != nil {
			instrument.AddEvent(ctx, "validation.result",
				attribute.String("outcome", "invalid"),
				attribute.String("error", err.Error()),
			)
			return err
		}
		instrument.AddEvent(ctx, "validation.result",
			attribute.String("outcome", "valid"),
			attribute.String("image.digest", cmd.ImageDigest),
			attribute.String("namespace", cmd.Namespace),
		)
		return nil
	})
}

func (s *ImageSecurityService) CreateWaiver(ctx context.Context, tenantID, imageDigest string, waiver contracts.SecurityExceptionWaiver) error {
	return instrument.Span(ctx, "image-security.service.create_waiver", func(ctx context.Context) error {
		instrument.SetAttrs(ctx,
			attribute.String("app.feature", "image-security"),
			attribute.String("app.role", "service"),
			attribute.String("tenant.id", tenantID),
		)
		if s.waivers == nil {
			return errors.NewDownstreamUnavailableError("waiver repository unavailable")
		}
		if waiver.ExceptionID == "" {
			waiver.ExceptionID = newID("waiv")
		}
		if tenantID == "" || imageDigest == "" || waiver.CVEID == "" || waiver.ApprovedBy == "" || waiver.Compensating == "" {
			return errors.NewValidationError("tenantId, imageDigest, cveId, approvedBy, and compensatingControls are required").At("imageDigest", "cveId", "approvedBy", "compensatingControls")
		}
		upperCVE := strings.ToUpper(waiver.CVEID)
		if strings.Contains(upperCVE, "BACKDOOR") || strings.Contains(upperCVE, "MALICIOUS") || strings.Contains(upperCVE, "PRIO-0") {
			return errors.NewValidationError("G01/PRIO-0 violation: waivers prohibited for PRIO-0 vulnerabilities")
		}
		if s.maxExceptionTTL > 0 && waiver.ExpiresAt.After(time.Now().UTC().Add(s.maxExceptionTTL)) {
			return errors.NewValidationError("G01 violation: waiver expiry exceeds cfg.exception.image_max_ttl")
		}
		return s.waivers.SaveWaiver(ctx, tenantID, imageDigest, waiver)
	})
}

func (s *ImageSecurityService) RecordRuntimeInventory(ctx context.Context, entry contracts.RuntimeDigestInventoryEntry) error {
	return instrument.Span(ctx, "image-security.service.record_inventory", func(ctx context.Context) error {
		instrument.SetAttrs(ctx,
			attribute.String("app.feature", "image-security"),
			attribute.String("app.role", "service"),
			attribute.String("tenant.id", entry.TenantID),
		)
		if s.inventory == nil {
			return errors.NewDownstreamUnavailableError("inventory repository unavailable")
		}
		if entry.ID == "" {
			entry.ID = newID("inv")
		}
		if entry.TenantID == "" || entry.ClusterID == "" || entry.Namespace == "" || entry.WorkloadName == "" || entry.ImageDigest == "" {
			return errors.NewValidationError("tenantId, clusterId, namespace, workloadName, and imageDigest are required").At("clusterId", "namespace", "workloadName", "imageDigest")
		}
		return s.inventory.UpsertRuntimeInventory(ctx, entry)
	})
}

func (s *ImageSecurityService) ListRuntimeInventory(ctx context.Context, tenantID string) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return instrument.SpanResult(ctx, "image-security.service.list_inventory", func(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
		instrument.SetAttrs(ctx,
			attribute.String("app.feature", "image-security"),
			attribute.String("app.role", "service"),
			attribute.String("tenant.id", tenantID),
		)
		if s.inventory == nil {
			return nil, errors.NewDownstreamUnavailableError("inventory repository unavailable")
		}
		if tenantID == "" {
			return nil, errors.NewValidationError("tenantId is required")
		}
		return s.inventory.ListRuntimeInventory(ctx, tenantID)
	})
}

func (s *ImageSecurityService) ListAllRuntimeInventory(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return instrument.SpanResult(ctx, "image-security.service.list_all_inventory", func(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
		if s.inventory == nil {
			return nil, errors.NewDownstreamUnavailableError("inventory repository unavailable")
		}
		return s.inventory.ListAllRuntimeInventory(ctx)
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "service"))
}

func (s *ImageSecurityService) FindWorkloadsByDigest(ctx context.Context, tenantID string, digest string) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return instrument.SpanResult(ctx, "image-security.service.find_by_digest", func(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
		instrument.SetAttrs(ctx,
			attribute.String("app.feature", "image-security"),
			attribute.String("app.role", "service"),
			attribute.String("tenant.id", tenantID),
			attribute.String("image.digest", digest),
		)
		if s.inventory == nil {
			return nil, errors.NewDownstreamUnavailableError("inventory repository unavailable")
		}
		if tenantID == "" || digest == "" {
			return nil, errors.NewValidationError("tenantId and digest are required").At("digest")
		}
		return s.inventory.FindWorkloadsByDigest(ctx, tenantID, digest)
	})
}

func (s *ImageSecurityService) SaveVEXStatement(ctx context.Context, tenantID string, stmt contracts.VEXStatement) error {
	return instrument.Span(ctx, "image-security.service.save_vex", func(ctx context.Context) error {
		if s.vex == nil {
			return errors.NewDownstreamUnavailableError("vex repository unavailable")
		}
		if tenantID == "" || stmt.TargetDigest == "" || stmt.CVEID == "" || stmt.ApprovedBy == "" {
			return errors.NewValidationError("D05 violation: tenantId, targetDigest, cveId, and approvedBy are required").At("targetDigest", "cveId", "approvedBy")
		}
		if stmt.VEXID == "" {
			stmt.VEXID = newID("vex")
		}
		return s.vex.SaveVEXStatement(ctx, tenantID, stmt)
	})
}

func (s *ImageSecurityService) ListActiveVEXByDigest(ctx context.Context, tenantID string, imageDigest string) ([]contracts.VEXStatement, error) {
	return instrument.SpanResult(ctx, "image-security.service.list_vex", func(ctx context.Context) ([]contracts.VEXStatement, error) {
		if s.vex == nil {
			return nil, errors.NewDownstreamUnavailableError("vex repository unavailable")
		}
		if tenantID == "" || imageDigest == "" {
			return nil, errors.NewValidationError("tenantId and imageDigest are required").At("imageDigest")
		}
		return s.vex.ListActiveVEXByDigest(ctx, tenantID, imageDigest)
	})
}

func (s *ImageSecurityService) QuarantineDigest(ctx context.Context, req contracts.QuarantineRequest) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return instrument.SpanResult(ctx, "image-security.service.quarantine_digest", func(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
		if s.quarantines == nil {
			return nil, errors.NewDownstreamUnavailableError("quarantine repository unavailable")
		}
		if req.TenantID == "" || req.ImageDigest == "" || req.Reason == "" || req.RevokedBy == "" {
			return nil, errors.NewValidationError("tenantId, imageDigest, reason, and revokedBy are required").At("imageDigest", "reason", "revokedBy")
		}
		if req.PlaybookRef == "" {
			req.PlaybookRef = "RB-I1"
		}
		if err := s.quarantines.QuarantineDigest(ctx, req); err != nil {
			return nil, err
		}
		if s.inventory == nil {
			return []contracts.RuntimeDigestInventoryEntry{}, nil
		}
		return s.inventory.FindWorkloadsByDigest(ctx, req.TenantID, req.ImageDigest)
	})
}

func (s *ImageSecurityService) TriggerStaleRescan(ctx context.Context, tenantID string, maxAge time.Duration) (int, error) {
	return instrument.SpanResult(ctx, "image-security.service.trigger_stale_rescan", func(ctx context.Context) (int, error) {
		if err := s.validateRescanArgs(tenantID); err != nil {
			return 0, err
		}
		if maxAge <= 0 {
			maxAge = 24 * time.Hour
		}
		entries, err := s.inventory.ListRuntimeInventory(ctx, tenantID)
		if err != nil {
			return 0, err
		}
		return s.rescanExpiredEntries(ctx, entries, time.Now().UTC().Add(-maxAge)), nil
	})
}

func (s *ImageSecurityService) validateRescanArgs(tenantID string) error {
	if s.inventory == nil {
		return errors.NewDownstreamUnavailableError("inventory repository unavailable")
	}
	if tenantID == "" {
		return errors.NewValidationError("tenantId is required")
	}
	return nil
}

func (s *ImageSecurityService) RescanRuntimeEntry(ctx context.Context, entry contracts.RuntimeDigestInventoryEntry) error {
	if _, err := s.AssessImageAdmission(ctx, contracts.ImageScanCommand{
		ImageDigest: entry.ImageDigest, ImageRepository: entry.ImageRepository, TenantID: entry.TenantID, Namespace: entry.Namespace,
	}); err != nil {
		return err
	}
	entry.LastScannedAt = time.Now().UTC()
	return s.RecordRuntimeInventory(ctx, entry)
}

func (s *ImageSecurityService) rescanExpiredEntries(ctx context.Context, entries []contracts.RuntimeDigestInventoryEntry, cutoff time.Time) int {
	rescanned := 0
	for _, entry := range entries {
		if entry.LastScannedAt.IsZero() || entry.LastScannedAt.Before(cutoff) {
			if entry.ImageRepository == "" {
				continue
			}
			if err := s.RescanRuntimeEntry(ctx, entry); err != nil {
				RecordRecovered(ctx, "rescan", err)
				instrument.Log(ctx, observability.LogLevelWarn, "image rescan failed", observability.String("error", err.Error()))
			}
			rescanned++
		}
	}
	return rescanned
}

func (s *ImageSecurityService) PageRuntimeInventory(ctx context.Context, tenantID string, lastID string, limit int) ([]contracts.RuntimeDigestInventoryEntry, error) {
	if s.inventory == nil {
		return nil, errors.NewDownstreamUnavailableError("inventory repository unavailable")
	}
	if tenantID == "" {
		return nil, errors.NewValidationError("tenantId is required")
	}
	return instrument.SpanResult(ctx, "image-security.service.page_inventory", func(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
		return s.inventory.PageRuntimeInventory(ctx, tenantID, lastID, limit)
	})
}
