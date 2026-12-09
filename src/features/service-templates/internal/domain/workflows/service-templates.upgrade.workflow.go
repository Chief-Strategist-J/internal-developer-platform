/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FLEET TEMPLATE UPGRADE WORKFLOW (§5, ADR-005)

 1. Role:
    - Pure domain workflow preparing non-destructive 3-way merge upgrade PR plans across fleet lineage
      and evaluating conflict/off-path state transitions without force-push.
 2. Invariants:
    - Target template version must be ACTIVE; policy-driven upgrades enforce E-12 ordering.
    - Lineage integrity is verified before scheduling 3-way merge.
    - Zero I/O, zero time.Now(), <= 30 lines and <= 5 params, zero comments below package.
*/
package workflows

import (
	"time"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/domain/machines"
	"internal-developer-platform/src/features/service-templates/internal/domain/rules"
)

type UpgradePRPlan struct {
	LineageID     string
	ServiceName   string
	FromVersion   string
	ToVersion     string
	BranchName    string
	SLADeadline   time.Time
	InitialStatus contracts.UpgradePRStatus
}

func PrepareUpgradePlan(
	targetTpl contracts.TemplateVersion,
	lineage contracts.ServiceLineage,
	cmd contracts.UpgradeBatchCommand,
	cfg contracts.ServiceTemplatesPolicyConfig,
	now time.Time,
) (UpgradePRPlan, error) {
	if err := validateUpgradePreconditions(targetTpl, cmd, cfg); err != nil {
		return UpgradePRPlan{}, err
	}
	if err := rules.ValidateLineageIntegrity(lineage, buildManifestFromLineage(lineage)); err != nil {
		return UpgradePRPlan{}, err
	}
	return UpgradePRPlan{
		LineageID: lineage.ID, ServiceName: lineage.ServiceName, FromVersion: lineage.TemplateVersion,
		ToVersion: targetTpl.SemVer, BranchName: rules.BuildUpgradeBranchName(targetTpl.TemplateID, targetTpl.SemVer),
		SLADeadline: rules.ComputeUpgradeSLADeadline(cmd.Class, now, cfg), InitialStatus: contracts.UpgradeStatusPending,
	}, nil
}

func validateUpgradePreconditions(targetTpl contracts.TemplateVersion, cmd contracts.UpgradeBatchCommand, cfg contracts.ServiceTemplatesPolicyConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if targetTpl.Status != contracts.TemplateStatusActive {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-UPG-03", "target template version for upgrade must be ACTIVE")
	}
	return rules.ValidatePolicyDrivenOrdering(cmd)
}

func buildManifestFromLineage(lineage contracts.ServiceLineage) contracts.LineageManifest {
	return contracts.LineageManifest{
		SchemaVersion: "1.0.0", TemplateID: lineage.TemplateID, TemplateVersion: lineage.TemplateVersion,
		TemplateCommitSHA: lineage.TemplateCommitSHA, ScaffoldedAt: lineage.ScaffoldedAt,
		GeneratorVersion: lineage.GeneratorVersion, ParametersDigest: lineage.ParametersDigest,
	}
}

func ApplyMergeOutcome(
	pr contracts.UpgradePR,
	hasConflicts bool,
	conflictFiles []string,
	currentStreak int,
	cfg contracts.ServiceTemplatesPolicyConfig,
) (contracts.UpgradePR, int, bool, error) {
	event := machines.EventOpenCleanPR
	if hasConflicts {
		event = machines.EventOpenConflictPR
	}
	nextStatus, err := machines.TransitionUpgradeState(pr.Status, event)
	if err != nil {
		return pr, currentStreak, false, err
	}
	pr.HasConflicts = hasConflicts
	pr.ConflictFiles = conflictFiles
	pr.Status = nextStatus
	nextStreak, offPath := rules.EvaluateOffPathStatus(currentStreak, hasConflicts, cfg)
	return pr, nextStreak, offPath, nil
}
