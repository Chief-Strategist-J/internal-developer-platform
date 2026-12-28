/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY WORKFLOW SPAN RUNNER (V.3 role 07, OB v4.0)

 1. Role:
    - Wraps pure domain/workflows steps in OTel child spans and emits workflow.step / rule.decision events.
 2. Invariants:
    - Preserves exact golden span tree while keeping domain/workflows completely free of context and OTel SDKs.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/domain/workflows"
	"internal-developer-platform/src/infra/observability/instrument"
)

func runImageSecurityWorkflow(ctx context.Context, cmd contracts.ImageScanCommand, now time.Time) (contracts.ImageAdmissionVerdict, error) {
	return instrument.SpanResult(ctx, "image-security.workflow.scan_dag", func(ctx context.Context) (contracts.ImageAdmissionVerdict, error) {
		instrument.SetAttrs(ctx,
			attribute.String("image.digest", cmd.ImageDigest),
			attribute.String("image.namespace", cmd.Namespace),
			attribute.String("app.feature", "image-security"),
			attribute.String("app.role", "workflow"),
		)
		if err := runSecretsCheckStep(ctx, cmd); err != nil {
			RecordRecovered(ctx, "secrets_check", err)
			return workflows.VerdictBlocked(cmd, fmt.Sprintf("CRITICAL security violation: %d embedded secrets detected", len(cmd.SecretsFound)),
				contracts.PriorityPrio0, len(cmd.SecretsFound)), nil
		}
		if err := runSBOMGuardStep(ctx, cmd); err != nil {
			RecordRecovered(ctx, "sbom_guard", err)
			return workflows.VerdictBlocked(cmd, err.Error(), contracts.PriorityPrio0, 0), nil
		}
		if err := runSlotProvenanceStep(ctx, cmd); err != nil {
			RecordRecovered(ctx, "slot_provenance", err)
			return workflows.VerdictBlocked(cmd, err.Error(), contracts.PriorityPrio0, 0), nil
		}
		return runCVEPolicyStep(ctx, cmd, now)
	})
}

func runSecretsCheckStep(ctx context.Context, cmd contracts.ImageScanCommand) error {
	return instrument.Span(ctx, "image-security.workflow.step.secrets_check", func(ctx context.Context) error {
		instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "secrets_check"), attribute.Int("secrets.count", len(cmd.SecretsFound)))
		if err := workflows.CheckSecretsStep(cmd); err != nil {
			instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "secrets_check"), attribute.String("outcome", "blocked"), attribute.Int("secrets.count", len(cmd.SecretsFound)))
			return err
		}
		instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "secrets_check"), attribute.String("outcome", "passed"))
		return nil
	})
}

func runSBOMGuardStep(ctx context.Context, cmd contracts.ImageScanCommand) error {
	return instrument.Span(ctx, "image-security.workflow.step.sbom_guard", func(ctx context.Context) error {
		isProd := strings.Contains(strings.ToLower(cmd.Namespace), "prod")
		instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "sbom_guard"), attribute.Bool("is_prod", isProd), attribute.Bool("has_sbom", cmd.SBOM != nil))
		if err := workflows.CheckSBOMGuardStep(cmd); err != nil {
			instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "sbom_guard"), attribute.String("outcome", "blocked"))
			return err
		}
		instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "sbom_guard"), attribute.String("outcome", "passed"))
		return nil
	})
}

func runSlotProvenanceStep(ctx context.Context, cmd contracts.ImageScanCommand) error {
	return instrument.Span(ctx, "image-security.workflow.step.slot_provenance", func(ctx context.Context) error {
		isProd := strings.Contains(strings.ToLower(cmd.Namespace), "prod")
		instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "slot_provenance"), attribute.Int("slot.count", len(cmd.PodSlots)), attribute.Bool("provenance.present", cmd.Provenance != nil))
		if err := workflows.CheckSlotAdmissionStep(cmd.PodSlots, isProd); err != nil {
			instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "slot_provenance"), attribute.String("outcome", "blocked"), attribute.String("violations", err.Error()))
			return err
		}
		if err := workflows.CheckProvenanceStep(cmd, isProd); err != nil {
			instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "slot_provenance"), attribute.String("outcome", "blocked"), attribute.String("provenance.reason", err.Error()))
			return err
		}
		instrument.AddEvent(ctx, "workflow.step", attribute.String("step.id", "slot_provenance"), attribute.String("outcome", "passed"))
		return nil
	})
}

func runCVEPolicyStep(ctx context.Context, cmd contracts.ImageScanCommand, now time.Time) (contracts.ImageAdmissionVerdict, error) {
	return instrument.SpanResult(ctx, "image-security.workflow.step.cve_policy", func(ctx context.Context) (contracts.ImageAdmissionVerdict, error) {
		verdict := workflows.EvaluateCVEPolicyStep(cmd, now)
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
		instrument.SetAttrs(ctx, attribute.Bool("image.admitted", verdict.Admitted), attribute.String("image.scan_status", string(verdict.ScanStatus)))
		return verdict, nil
	})
}
