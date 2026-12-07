/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY SCAN WORKFLOW (V.3 role 09, OB v4.0)

 1. Role:
    - Orchestrates the admission scan DAG: secrets check → SBOM guard → slot/provenance check →
      CVE policy evaluation. Each phase is a named child span (OB-10, OB-40 workflow.step event).
    - Rules layer (EvaluateImageSecurityPolicy) is called through an instrumentation wrapper
      that emits a rule.decision event; the pure rule function carries no tracing import (OB-11).
 2. Invariants:
    - Every step span carries code location via instrument.Span (OB-20).
    - Zero inline comments below this header.
*/
package workflows

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

func ExecuteImageSecurityWorkflow(ctx context.Context, cmd contracts.ImageScanCommand, now time.Time) (contracts.ImageAdmissionVerdict, error) {
	return instrument.SpanResult(ctx, "image-security.workflow.scan_dag", func(ctx context.Context) (contracts.ImageAdmissionVerdict, error) {
		instrument.SetAttrs(ctx,
			attribute.String("image.digest", cmd.ImageDigest),
			attribute.String("image.namespace", cmd.Namespace),
			attribute.String("app.feature", "image-security"),
			attribute.String("app.role", "workflow"),
		)

		if err := runSecretsCheckStep(ctx, cmd); err != nil {
			return verdictBlocked(cmd, fmt.Sprintf("CRITICAL security violation: %d embedded secrets detected", len(cmd.SecretsFound)),
				contracts.PriorityPrio0, len(cmd.SecretsFound)), nil
		}

		if err := runSBOMGuardStep(ctx, cmd); err != nil {
			return verdictBlocked(cmd, err.Error(), contracts.PriorityPrio0, 0), nil
		}

		if err := runSlotProvenanceStep(ctx, cmd); err != nil {
			return verdictBlocked(cmd, err.Error(), contracts.PriorityPrio0, 0), nil
		}

		return runCVEPolicyStep(ctx, cmd, now)
	})
}

func runSecretsCheckStep(ctx context.Context, cmd contracts.ImageScanCommand) error {
	return instrument.Span(ctx, "image-security.workflow.step.secrets_check", func(ctx context.Context) error {
		instrument.AddEvent(ctx, "workflow.step",
			attribute.String("step.id", "secrets_check"),
			attribute.Int("secrets.count", len(cmd.SecretsFound)),
		)
		if len(cmd.SecretsFound) > 0 {
			instrument.AddEvent(ctx, "workflow.step",
				attribute.String("step.id", "secrets_check"),
				attribute.String("outcome", "blocked"),
				attribute.Int("secrets.count", len(cmd.SecretsFound)),
			)
			return errors.NewValidationError(fmt.Sprintf("%d embedded secrets found", len(cmd.SecretsFound)))
		}
		instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "secrets_check"), attribute.String("outcome", "passed"))
		return nil
	})
}

func runSBOMGuardStep(ctx context.Context, cmd contracts.ImageScanCommand) error {
	return instrument.Span(ctx, "image-security.workflow.step.sbom_guard", func(ctx context.Context) error {
		isProd := strings.Contains(strings.ToLower(cmd.Namespace), "prod")
		instrument.AddEvent(ctx, "workflow.step",
			attribute.String("step.id", "sbom_guard"),
			attribute.Bool("is_prod", isProd),
			attribute.Bool("has_sbom", cmd.SBOM != nil),
		)
		if isProd && (cmd.SBOM == nil || strings.TrimSpace(cmd.SBOM.Signature) == "") {
			instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "sbom_guard"), attribute.String("outcome", "blocked"))
			return errors.NewValidationError("P0-02 violation: production workloads require cryptographically signed SBOM attestation")
		}
		instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "sbom_guard"), attribute.String("outcome", "passed"))
		return nil
	})
}

func runSlotProvenanceStep(ctx context.Context, cmd contracts.ImageScanCommand) error {
	return instrument.Span(ctx, "image-security.workflow.step.slot_provenance", func(ctx context.Context) error {
		isProd := strings.Contains(strings.ToLower(cmd.Namespace), "prod")
		instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "slot_provenance"), attribute.Int("slot.count", len(cmd.PodSlots)), attribute.Bool("provenance.present", cmd.Provenance != nil))
		if err := validateSlotAdmissionStep(ctx, cmd.PodSlots, isProd); err != nil {
			return err
		}
		if err := validateProvenanceStep(ctx, cmd, isProd); err != nil {
			return err
		}
		instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "slot_provenance"), attribute.String("outcome", "passed"))
		return nil
	})
}

func validateSlotAdmissionStep(ctx context.Context, slots []contracts.PodSlotImageRef, isProd bool) error {
	if len(slots) == 0 {
		return nil
	}
	ok, violations := rules.ValidatePodSlotsAdmission(slots, isProd)
	if ok {
		return nil
	}
	instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "slot_provenance"), attribute.String("outcome", "blocked"), attribute.String("violations", strings.Join(violations, "; ")))
	return errors.NewValidationError(strings.Join(violations, "; "))
}

func validateProvenanceStep(ctx context.Context, cmd contracts.ImageScanCommand, isProd bool) error {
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
	instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "slot_provenance"), attribute.String("outcome", "blocked"), attribute.String("provenance.reason", reason))
	return errors.NewValidationError(reason)
}

func runCVEPolicyStep(ctx context.Context, cmd contracts.ImageScanCommand, now time.Time) (contracts.ImageAdmissionVerdict, error) {
	return instrument.SpanResult(ctx, "image-security.workflow.step.cve_policy", func(ctx context.Context) (contracts.ImageAdmissionVerdict, error) {
		verdict := rules.EvaluateImageSecurityPolicy(cmd, now)
		instrument.AddEvent(ctx, "rule.decision",
			attribute.String("rule.table", "image_security_policy"),
			attribute.String("decision", string(verdict.ScanStatus)),
			attribute.Bool("image.admitted", verdict.Admitted),
			attribute.Int("prio0.count", verdict.Prio0Count),
			attribute.Int("prio1.count", verdict.Prio1Count),
			attribute.Int("prio2.count", verdict.Prio2Count),
			attribute.String("highest_priority", string(verdict.HighestPriority)),
			attribute.Bool("waiver.applied", verdict.WaiverApplied),
		)
		instrument.SetAttrs(ctx,
			attribute.Bool("image.admitted", verdict.Admitted),
			attribute.String("image.scan_status", string(verdict.ScanStatus)),
		)
		return verdict, nil
	})
}

func verdictBlocked(cmd contracts.ImageScanCommand, reason string, prio contracts.PriorityClass, p0 int) contracts.ImageAdmissionVerdict {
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



