/*
ALGORITHM & ARCHITECTURE BLUEPRINT: UPGRADE & LINEAGE INTEGRITY RULES (§5, ADR-004, ADR-005)

 1. Role:
    - Verifies .platform/lineage.json integrity against persisted lineage records (P0-05, E-09).
    - Enforces policy-driven upgrade ordering (E-12: template fix lands before policy DENY promotion).
    - Computes Routine/Security/Policy-Driven upgrade SLA deadlines and off-path drift flags (E-08).
 2. Invariants:
    - Never reads system clock directly; receives now time.Time from service layer.
    - Pure domain checks, <= 30 lines and <= 5 params per function, zero comments below package.
*/
package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
)

func ComputeParametersDigest(answers []contracts.TemplateAnswer) string {
	sorted := make([]contracts.TemplateAnswer, len(answers))
	copy(sorted, answers)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Key < sorted[j].Key
	})
	sum := sha256.New()
	for _, a := range sorted {
		sum.Write([]byte(a.Key + "=" + a.Value + "\n"))
	}
	return "sha256:" + hex.EncodeToString(sum.Sum(nil))
}

func ValidateLineageIntegrity(lineage contracts.ServiceLineage, manifest contracts.LineageManifest) error {
	if hasEmbeddedCredentials(lineage.RepoURL) {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-LIN-01", "lineage repoUrl must not contain embedded credentials")
	}
	if lineage.TemplateID != manifest.TemplateID || lineage.TemplateVersion != manifest.TemplateVersion {
		return contracts.NewDomainError(contracts.DomainErrConflict, "ST-LIN-02", "lineage manifest template identity was manually altered")
	}
	if lineage.TemplateCommitSHA != manifest.TemplateCommitSHA || lineage.ParametersDigest != manifest.ParametersDigest {
		return contracts.NewDomainError(contracts.DomainErrConflict, "ST-LIN-03", "lineage manifest commit SHA or parameters digest mismatch")
	}
	return nil
}

func ValidatePolicyDrivenOrdering(cmd contracts.UpgradeBatchCommand) error {
	if cmd.Class == contracts.UpgradeClassPolicyDriven && cmd.PolicyPromoted && !cmd.TemplateFixedPre {
		return contracts.NewDomainError(
			contracts.DomainErrRuleViolated,
			"ST-UPG-01",
			"E-12 violation: template fix must land and pass before policy promotion to DENY",
		)
	}
	if cmd.Class == contracts.UpgradeClassSecurity && strings.TrimSpace(cmd.CVEID) == "" {
		return contracts.NewDomainError(contracts.DomainErrValidation, "ST-UPG-02", "security-class upgrade requires non-empty CVE identifier")
	}
	return nil
}

func ComputeUpgradeSLADeadline(
	class contracts.UpgradeClass,
	now time.Time,
	cfg contracts.ServiceTemplatesPolicyConfig,
) time.Time {
	days := cfg.RoutineUpgradeSLADays
	if class == contracts.UpgradeClassSecurity || class == contracts.UpgradeClassPolicyDriven {
		days = cfg.SecurityUpgradeSLADays
	}
	return now.UTC().Add(time.Duration(days) * 24 * time.Hour)
}

func EvaluateOffPathStatus(
	currentStreak int,
	hasConflicts bool,
	cfg contracts.ServiceTemplatesPolicyConfig,
) (int, bool) {
	if !hasConflicts {
		return 0, false
	}
	nextStreak := currentStreak + 1
	return nextStreak, nextStreak >= cfg.MaxConflictStreakForOffPath
}

func BuildUpgradeBranchName(templateID string, targetSemVer string) string {
	cleanID := strings.ReplaceAll(strings.TrimSpace(templateID), "/", "-")
	cleanVer := strings.ReplaceAll(strings.TrimSpace(targetSemVer), "/", "-")
	return fmt.Sprintf("chore/platform-upgrade-%s-%s", cleanID, cleanVer)
}

func ShouldUpgradeLineage(lineage contracts.ServiceLineage, targetTpl contracts.TemplateVersion) bool {
	return lineage.TemplateVersionID != targetTpl.ID
}

func ValidateExpectedVersion(expected int64, current int64) error {
	if expected <= 0 {
		return contracts.NewDomainError(contracts.DomainErrValidation, "ST-VER-01", "expected version must be positive")
	}
	if expected != current {
		return contracts.NewDomainError(contracts.DomainErrPreconditionFailed, "ST-VER-02", fmt.Sprintf("expected version %d does not match current version %d", expected, current))
	}
	return nil
}
