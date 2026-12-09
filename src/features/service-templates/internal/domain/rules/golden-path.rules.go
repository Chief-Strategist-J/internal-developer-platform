/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GOLDEN PATH CONTRACT RULES (§2.1..§2.5, ADR-003)

 1. Role:
    - Enforces Golden Path compliance by construction across all five §2 pillars:
      Build & Image, Runtime Manifests, Secrets & Config, Operability, and Repo Governance.
 2. Invariants:
    - Zero exceptions allowed for POD-04..07/11, IMG-01..04, SEC-01..03, NET-01..03, AVL-01..02.
    - Pure deterministic domain checks, <= 30 lines and <= 5 params per function, zero comments below package.
*/
package rules

import (
	"internal-developer-platform/src/features/service-templates/internal/contracts"
)

func EvaluateGoldenPathCompliance(variant contracts.TemplateVariant, ev contracts.GoldenPathEvidence) error {
	if err := checkBuildAndImage(ev); err != nil {
		return err
	}
	if err := checkRuntimeManifests(variant, ev); err != nil {
		return err
	}
	if err := checkSecretsAndOperability(ev); err != nil {
		return err
	}
	return checkRepoGovernance(ev)
}

func checkBuildAndImage(ev contracts.GoldenPathEvidence) error {
	if !ev.RunAsNonRoot || ev.AllowPrivEscalation || !ev.CapabilitiesDroppedAll || !ev.SeccompRuntimeDefault {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "POD-04..07", "container must run non-root with dropped capabilities, no escalation, and RuntimeDefault seccomp")
	}
	if !ev.ReadOnlyRootFS || len(ev.ExplicitWritableMounts) == 0 {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "POD-11", "readOnlyRootFilesystem with explicit writable mounts is required")
	}
	if !ev.BaseImagePinnedDigest || ev.ImagePullPolicy == "" {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "IMG-02..04", "base image must be digest-pinned with explicit imagePullPolicy")
	}
	return checkRequiredCIStages(ev.CIPipelineStages)
}

func checkRequiredCIStages(stages []string) error {
	required := []string{"build", "test", "scan", "sbom", "sign", "attest"}
	for _, stage := range required {
		if !containsString(stages, stage) {
			return contracts.NewDomainError(contracts.DomainErrRuleViolated, "IMG-01", "CI pipeline missing mandatory stage: "+stage)
		}
	}
	return nil
}

func checkRuntimeManifests(variant contracts.TemplateVariant, ev contracts.GoldenPathEvidence) error {
	if !ev.HasCanaryRollout || !ev.HasAnalysisTemplate {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "GIT-04", "Argo Rollouts canary with AnalysisTemplate is mandatory")
	}
	if !ev.HasResourceRequests || !ev.HasResourceLimits || !ev.HasGovernanceLabels {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "TEN-01..04", "CPU/memory requests, limits, and governance labels are mandatory")
	}
	if ev.HasAutoscaler && ev.StaticReplicasPresent {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "GIT-03", "static replicas must not be rendered in Git when an autoscaler is present")
	}
	return checkAvailabilityAndMesh(variant, ev)
}

func checkAvailabilityAndMesh(variant contracts.TemplateVariant, ev contracts.GoldenPathEvidence) error {
	if !ev.HasPDB || ev.PDBUnhealthyPolicy != "AlwaysAllow" {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "AVL-01..02", "PodDisruptionBudget with AlwaysAllow unhealthy eviction policy is mandatory")
	}
	if !ev.HasNetworkPolicyAllow || ev.HasEnvoyOrWasmFilter {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "NET-01..03", "app-level NetworkPolicy over default-deny required; EnvoyFilter/WasmPlugin prohibited")
	}
	if !ev.HasHealthProbes {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-GP-PROBES", "readiness and liveness probes are required")
	}
	if variant == contracts.VariantStateful && (!ev.HasStatefulRetention || !ev.HasBackupPlanSelector) {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "STO-02..03", "stateful templates require retention label and backup plan selector")
	}
	return nil
}

func checkSecretsAndOperability(ev contracts.GoldenPathEvidence) error {
	if !ev.SecretRefsOnly || ev.HasSubPathSecretMount || ev.SecretMechanism == "" {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "SEC-01..03", "secret references only via configured D-SEC mechanism with no subPath mounts required")
	}
	if !ev.HasTelemetryWired || !ev.HasSLOsAndAlerts || !ev.HasRunbookLink || !ev.HasOwnershipMetadata {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-GP-OBS", "telemetry, default SLOs/alerts, runbook link, and ownership metadata are mandatory")
	}
	return nil
}

func checkRepoGovernance(ev contracts.GoldenPathEvidence) error {
	if !ev.HasBranchProtection || !ev.HasCodeownersLineage {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-GP-GOV", "branch protection rulesets and CODEOWNERS protection for lineage file are required")
	}
	return nil
}
