/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY SERVICE (V.3 role 07)

 1. Role:
    - Coordinates vulnerability/SBOM scanning, active waiver lookup, policy evaluation,
      durable scan ledger persistence, and runtime digest inventory tracking.
 2. Invariants:
    - Fail-closed on scanner errors when vulnerabilities are not pre-supplied.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/domain/workflows"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

type ImageSecurityService struct {
	scanner   ports.ImageSecurityScannerPort
	waivers   ports.SecurityWaiverRepositoryPort
	scans     ports.ImageScanRepositoryPort
	inventory ports.RuntimeInventoryRepositoryPort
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

func (s *ImageSecurityService) AssessImageAdmission(ctx context.Context, cmd contracts.ImageScanCommand) (contracts.ImageAdmissionVerdict, error) {
	return observability.RunTraced(ctx, "image_security.assess_admission", func(ctx context.Context) (contracts.ImageAdmissionVerdict, error) {
		if err := contracts.ValidateImageScanCommand(cmd); err != nil {
			return contracts.ImageAdmissionVerdict{}, err
		}

		if s.scanner != nil && len(cmd.Vulnerabilities) == 0 {
			cves, secrets, err := s.scanner.ScanImage(ctx, cmd.ImageRepository, cmd.ImageDigest)
			if err != nil {
				return contracts.ImageAdmissionVerdict{
					Admitted:    false,
					ScanStatus:  contracts.ScanStatusBlocked,
					BlockReason: "scanner unavailable (fail-closed): " + err.Error(),
				}, err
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

		if s.waivers != nil && cmd.ActiveWaiver == nil && len(cmd.Vulnerabilities) > 0 {
			for _, v := range cmd.Vulnerabilities {
				w, wErr := s.waivers.GetActiveWaiver(ctx, cmd.TenantID, cmd.ImageDigest, v.CVEID)
				if wErr == nil && w != nil {
					cmd.ActiveWaiver = w
					break
				}
			}
		}

		verdict, err := workflows.ExecuteImageSecurityWorkflow(ctx, cmd, time.Now().UTC())
		if err != nil {
			return contracts.ImageAdmissionVerdict{}, err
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
	}, attribute.String("image.digest", cmd.ImageDigest), attribute.String("namespace", cmd.Namespace))
}

func (s *ImageSecurityService) CreateWaiver(ctx context.Context, tenantID, imageDigest string, waiver contracts.SecurityExceptionWaiver) error {
	if s.waivers == nil {
		return errors.NewDownstreamUnavailableError("waiver repository unavailable")
	}
	if waiver.ExceptionID == "" {
		waiver.ExceptionID = newID("waiv")
	}
	if tenantID == "" || imageDigest == "" || waiver.CVEID == "" || waiver.ApprovedBy == "" || waiver.Compensating == "" {
		return errors.NewValidationError("tenantId, imageDigest, cveId, approvedBy, and compensatingControls are required")
	}
	return s.waivers.SaveWaiver(ctx, tenantID, imageDigest, waiver)
}

func (s *ImageSecurityService) RecordRuntimeInventory(ctx context.Context, entry contracts.RuntimeDigestInventoryEntry) error {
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
}

func (s *ImageSecurityService) ListRuntimeInventory(ctx context.Context, tenantID string) ([]contracts.RuntimeDigestInventoryEntry, error) {
	if s.inventory == nil {
		return nil, errors.NewDownstreamUnavailableError("inventory repository unavailable")
	}
	if tenantID == "" {
		return nil, errors.NewValidationError("tenantId is required")
	}
	return s.inventory.ListRuntimeInventory(ctx, tenantID)
}

func (s *ImageSecurityService) FindWorkloadsByDigest(ctx context.Context, tenantID string, digest string) ([]contracts.RuntimeDigestInventoryEntry, error) {
	if s.inventory == nil {
		return nil, errors.NewDownstreamUnavailableError("inventory repository unavailable")
	}
	if tenantID == "" || digest == "" {
		return nil, errors.NewValidationError("tenantId and digest are required")
	}
	return s.inventory.FindWorkloadsByDigest(ctx, tenantID, digest)
}
