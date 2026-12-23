/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY PURE SCAN WORKFLOW (BL-03, F-02)

 1. Role:
    - Pure domain evaluation steps for admission scan DAG: secrets check -> SBOM guard -> slot/provenance check -> CVE policy.
 2. Invariants:
    - Zero context, OTel/telemetry SDK, IO, or clock calls; instrumentation lives in service layer.
    - Zero inline comments below this header.
*/
package workflows

import (
	"fmt"
	"strings"
	"time"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/domain/rules"
	"internal-developer-platform/src/shared/errors"
)

func CheckSecretsStep(cmd contracts.ImageScanCommand) error {
	if len(cmd.SecretsFound) > 0 {
		return errors.NewValidationError(fmt.Sprintf("%d embedded secrets found", len(cmd.SecretsFound)))
	}
	return nil
}

func CheckSBOMGuardStep(cmd contracts.ImageScanCommand) error {
	isProd := strings.Contains(strings.ToLower(cmd.Namespace), "prod")
	if isProd && (cmd.SBOM == nil || strings.TrimSpace(cmd.SBOM.Signature) == "") {
		return errors.NewValidationError("P0-02 violation: production workloads require cryptographically signed SBOM attestation")
	}
	return nil
}

func CheckSlotAdmissionStep(slots []contracts.PodSlotImageRef, isProd bool) error {
	if len(slots) == 0 {
		return nil
	}
	ok, violations := rules.ValidatePodSlotsAdmission(slots, isProd)
	if ok {
		return nil
	}
	return errors.NewValidationError(strings.Join(violations, "; "))
}

func CheckProvenanceStep(cmd contracts.ImageScanCommand, isProd bool) error {
	if !isProd || cmd.Provenance == nil {
		return nil
	}
	trusted := cmd.TrustedBuilders
	if len(trusted) == 0 {
		trusted = []string{"cloud-build", "github-actions-idp"}
	}
	allowed := cmd.RepoAllowlist
	if len(allowed) == 0 {
		allowed = []string{cmd.ImageRepository}
	}
	ok, reason := rules.ValidateImageProvenance(cmd.Provenance, trusted, allowed)
	if ok {
		return nil
	}
	return errors.NewValidationError(reason)
}

func EvaluateCVEPolicyStep(cmd contracts.ImageScanCommand, now time.Time) contracts.ImageAdmissionVerdict {
	return rules.EvaluateImageSecurityPolicy(cmd, now)
}

func ExecuteImageSecurityWorkflow(cmd contracts.ImageScanCommand, now time.Time) (contracts.ImageAdmissionVerdict, error) {
	if err := CheckSecretsStep(cmd); err != nil {
		return VerdictBlocked(cmd, fmt.Sprintf("CRITICAL security violation: %d embedded secrets detected", len(cmd.SecretsFound)),
			contracts.PriorityPrio0, len(cmd.SecretsFound)), nil
	}
	if err := CheckSBOMGuardStep(cmd); err != nil {
		return VerdictBlocked(cmd, err.Error(), contracts.PriorityPrio0, 0), nil
	}
	isProd := strings.Contains(strings.ToLower(cmd.Namespace), "prod")
	if err := CheckSlotAdmissionStep(cmd.PodSlots, isProd); err != nil {
		return VerdictBlocked(cmd, err.Error(), contracts.PriorityPrio0, 0), nil
	}
	if err := CheckProvenanceStep(cmd, isProd); err != nil {
		return VerdictBlocked(cmd, err.Error(), contracts.PriorityPrio0, 0), nil
	}
	return EvaluateCVEPolicyStep(cmd, now), nil
}

func VerdictBlocked(cmd contracts.ImageScanCommand, reason string, prio contracts.PriorityClass, p0 int) contracts.ImageAdmissionVerdict {
	return contracts.ImageAdmissionVerdict{
		Admitted:        false,
		ScanStatus:      contracts.ScanStatusBlocked,
		BlockReason:     reason,
		HasValidSBOM:    cmd.SBOM != nil,
		WaiverApplied:   false,
		HighestPriority: prio,
		Prio0Count:      p0,
	}
}
