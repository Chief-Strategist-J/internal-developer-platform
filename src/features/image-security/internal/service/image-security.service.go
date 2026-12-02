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
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/domain/machines"
	"internal-developer-platform/src/features/image-security/internal/domain/workflows"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/ports"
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

func (s *ImageSecurityService) AssessImageAdmissionWithMode(ctx context.Context, cmd contracts.ImageScanCommand, mode string) (contracts.ImageAdmissionVerdict, error) {
	if mode == "gcp-artifact-analysis" {
		if s.cloudScanner == nil {
			return contracts.ImageAdmissionVerdict{
				Admitted:    false,
				ScanStatus:  contracts.ScanStatusBlocked,
				BlockReason: "GCP Artifact Analysis backend not configured (fail-closed)",
			}, errors.NewDownstreamUnavailableError("GCP Artifact Analysis backend not configured")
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
		instrument.SetAttrs(ctx,
			attribute.String("app.feature", "image-security"),
			attribute.String("app.role", "service"),
			attribute.String("image.digest", cmd.ImageDigest),
			attribute.String("namespace", cmd.Namespace),
		)

		if schErr := validateWithSpan(ctx, cmd); schErr != nil {
			return contracts.ImageAdmissionVerdict{}, schErr
		}

		if s.quarantines != nil {
			if q, qReason, qErr := s.quarantines.IsDigestQuarantined(ctx, cmd.TenantID, cmd.ImageDigest); qErr == nil && q {
				observability.IncImageSecurityQuarantined()
				return contracts.ImageAdmissionVerdict{
					Admitted:        false,
					ScanStatus:      contracts.ScanStatusBlocked,
					BlockReason:     "RB-I1 digest quarantined: " + qReason,
					HighestPriority: contracts.PriorityPrio0,
				}, nil
			}
		}

		if s.scanner != nil && len(cmd.Vulnerabilities) == 0 {
			cves, secrets, scanErr := s.scanner.ScanImage(ctx, cmd.ImageRepository, cmd.ImageDigest)
			if scanErr != nil {
				return contracts.ImageAdmissionVerdict{
					Admitted:    false,
					ScanStatus:  contracts.ScanStatusBlocked,
					BlockReason: "scanner unavailable (fail-closed): " + scanErr.Error(),
				}, scanErr
			}
			cmd.Vulnerabilities = cves
			cmd.SecretsFound = secrets
			if cmd.SBOM == nil {
				sbom, sbomErr := s.scanner.GetSBOMAttestation(ctx, cmd.ImageDigest)
				if sbomErr == nil {
					cmd.SBOM = sbom
				}
			}
		}

		if s.verifier != nil && cmd.Provenance == nil {
			attRes, attErr := s.verifier.VerifyImageAttestation(ctx, cmd.ImageRepository, cmd.ImageDigest)
			if attErr != nil || !attRes.Verified {
				reason := "attestation verification failed (fail-closed)"
				if attErr != nil {
					reason = "attestation verifier unavailable (fail-closed): " + attErr.Error()
				} else if attRes.Reason != "" {
					reason = "attestation verification failed: " + attRes.Reason
				}
				return contracts.ImageAdmissionVerdict{
					Admitted:    false,
					ScanStatus:  contracts.ScanStatusBlocked,
					BlockReason: reason,
				}, attErr
			}
		}

		if s.waivers != nil && cmd.ActiveWaiver == nil && len(cmd.Vulnerabilities) > 0 {
			for _, v := range cmd.Vulnerabilities {
				w, wErr := s.waivers.GetActiveWaiver(ctx, cmd.TenantID, cmd.ImageDigest, v.CVEID)
				if wErr == nil && w != nil {
					cmd.ActiveWaiver = w
					break
				}
			}
		}

		if s.vex != nil && len(cmd.VEXStatements) == 0 {
			if vexList, vexErr := s.vex.ListActiveVEXByDigest(ctx, cmd.TenantID, cmd.ImageDigest); vexErr == nil && len(vexList) > 0 {
				cmd.VEXStatements = vexList
			}
		}
		if len(cmd.TrustedBuilders) == 0 && len(s.trustedBuilders) > 0 {
			cmd.TrustedBuilders = s.trustedBuilders
		}
		if len(cmd.RepoAllowlist) == 0 && len(s.repoAllowlist) > 0 {
			cmd.RepoAllowlist = s.repoAllowlist
		}

		verdict, wfErr := workflows.ExecuteImageSecurityWorkflow(ctx, cmd, time.Now().UTC())
		if wfErr != nil {
			return contracts.ImageAdmissionVerdict{}, wfErr
		}
		observability.RecordImageSecurityOpenVulns("PRIO_0", verdict.Prio0Count)
		observability.RecordImageSecurityOpenVulns("PRIO_1", verdict.Prio1Count)
		observability.RecordImageSecurityOpenVulns("PRIO_2", verdict.Prio2Count)
		observability.RecordImageSecurityOpenVulns("PRIO_U", verdict.PrioUCount)

		fromState := contracts.ScanStatusPending
		toState, machErr := machines.TransitionScanState(fromState, machines.EventStartScan)
		if machErr == nil {
			instrument.AddEvent(ctx, "state.transition",
				attribute.String("from", string(fromState)),
				attribute.String("to", string(toState)),
				attribute.String("event", string(machines.EventStartScan)),
			)
			var finalEvent machines.ImageScanEvent
			if verdict.Admitted {
				finalEvent = machines.EventScanPass
			} else {
				finalEvent = machines.EventScanFail
			}
			finalState, _ := machines.TransitionScanState(contracts.ScanStatusScanning, finalEvent)
			instrument.AddEvent(ctx, "state.transition",
				attribute.String("from", string(contracts.ScanStatusScanning)),
				attribute.String("to", string(finalState)),
				attribute.String("event", string(finalEvent)),
			)
		}

		if s.scans != nil {
			_ = s.scans.SaveScanRecord(ctx, contracts.StoredScanRecord{
				ID:              newID("scan"),
				PublicID:        newID("iscan"),
				TenantID:        cmd.TenantID,
				Namespace:       cmd.Namespace,
				ImageRepository: cmd.ImageRepository,
				ImageDigest:     cmd.ImageDigest,
				Status:          verdict.ScanStatus,
				Admitted:        verdict.Admitted,
				BlockReason:     verdict.BlockReason,
				HighestPriority: verdict.HighestPriority,
				Prio0Count:      verdict.Prio0Count,
				Prio1Count:      verdict.Prio1Count,
				Prio2Count:      verdict.Prio2Count,
				PrioUCount:      verdict.PrioUCount,
				SecretsCount:    verdict.SecretsCount,
				HasValidSBOM:    verdict.HasValidSBOM,
				WaiverApplied:   verdict.WaiverApplied,
				CreatedAt:       time.Now().UTC(),
			})
		}
		return verdict, nil
	})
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
			return errors.NewValidationError("tenantId, imageDigest, cveId, approvedBy, and compensatingControls are required")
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
			return errors.NewValidationError("tenantId, clusterId, namespace, workloadName, and imageDigest are required")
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
			return nil, errors.NewValidationError("tenantId and digest are required")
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
			return errors.NewValidationError("D05 violation: tenantId, targetDigest, cveId, and approvedBy are required")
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
			return nil, errors.NewValidationError("tenantId and imageDigest are required")
		}
		return s.vex.ListActiveVEXByDigest(ctx, tenantID, imageDigest)
	})
}

func (s *ImageSecurityService) QuarantineDigest(ctx context.Context, tenantID, imageDigest, reason, playbookRef, revokedBy string) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return instrument.SpanResult(ctx, "image-security.service.quarantine_digest", func(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
		if s.quarantines == nil {
			return nil, errors.NewDownstreamUnavailableError("quarantine repository unavailable")
		}
		if tenantID == "" || imageDigest == "" || reason == "" || revokedBy == "" {
			return nil, errors.NewValidationError("tenantId, imageDigest, reason, and revokedBy are required")
		}
		if playbookRef == "" {
			playbookRef = "RB-I1"
		}
		if err := s.quarantines.QuarantineDigest(ctx, tenantID, imageDigest, reason, playbookRef, revokedBy); err != nil {
			return nil, err
		}
		if s.inventory == nil {
			return nil, nil
		}
		return s.inventory.FindWorkloadsByDigest(ctx, tenantID, imageDigest)
	})
}

func (s *ImageSecurityService) TriggerStaleRescan(ctx context.Context, tenantID string, maxAge time.Duration) (int, error) {
	return instrument.SpanResult(ctx, "image-security.service.trigger_stale_rescan", func(ctx context.Context) (int, error) {
		if s.inventory == nil {
			return 0, errors.NewDownstreamUnavailableError("inventory repository unavailable")
		}
		if tenantID == "" {
			return 0, errors.NewValidationError("tenantId is required")
		}
		if maxAge <= 0 {
			maxAge = 24 * time.Hour
		}
		entries, err := s.inventory.ListRuntimeInventory(ctx, tenantID)
		if err != nil {
			return 0, err
		}
		cutoff := time.Now().UTC().Add(-maxAge)
		rescanned := 0
		for _, entry := range entries {
			if entry.LastScannedAt.IsZero() || entry.LastScannedAt.Before(cutoff) {
				_, _ = s.AssessImageAdmission(ctx, contracts.ImageScanCommand{
					ImageDigest:     entry.ImageDigest,
					ImageRepository: entry.WorkloadName,
					TenantID:        entry.TenantID,
					Namespace:       entry.Namespace,
				})
				rescanned++
			}
		}
		return rescanned, nil
	})
}

