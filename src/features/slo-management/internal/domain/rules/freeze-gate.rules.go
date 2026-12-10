/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FEATURE FREEZE GATE & OVERRIDE AUTHORIZATION RULES (TIER 3, P1-02, P1-2)

 1. Role:
    - Evaluates CI/CD deployment budget gate decisions when an SLO is FROZEN / budget exhausted.
    - Authorizes VP/Director override creation solely from verified caller roles (never body fields).
    - Computes SHA-256 hex token digests and verifies tokens via subtle.ConstantTimeCompare.
 2. Invariants:
    - Pure domain rules: zero I/O, zero time.Now(), <= 30 non-blank lines, <= 5 params, zero inline comments.
*/
package rules

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
	"time"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
)

func HashOverrideToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

func ConstantTimeTokenHashMatch(expectedHex string, candidateRaw string) bool {
	if strings.TrimSpace(candidateRaw) == "" || len(expectedHex) != 64 {
		return false
	}
	candidateHex := HashOverrideToken(candidateRaw)
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(expectedHex)), []byte(candidateHex)) == 1
}

func AuthorizeOverrideApprover(callerRoles []string, cfg contracts.SLOPolicyConfig) (string, error) {
	for _, role := range callerRoles {
		norm := strings.ToUpper(strings.TrimSpace(role))
		for _, allowed := range cfg.AllowedApproverRoles {
			if norm == strings.ToUpper(strings.TrimSpace(allowed)) {
				return norm, nil
			}
		}
	}
	return "", contracts.NewDomainError(contracts.DomainErrForbidden, "SLO-OVR-AUTH-01", "VP_ENGINEERING or DIRECTOR role is required to issue a budget override")
}

func ValidateCreateOverride(
	slo contracts.SLODefinition,
	cmd contracts.CreateOverrideCommand,
	freezeActive bool,
	cfg contracts.SLOPolicyConfig,
) (string, error) {
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	approverRole, err := AuthorizeOverrideApprover(cmd.CallerRoles, cfg)
	if err != nil {
		return "", err
	}
	if !freezeActive && slo.Status != contracts.SLOStatusFrozen {
		return "", contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-OVR-01", "cannot issue override when no error budget freeze is active")
	}
	if cmd.TTLSeconds <= 0 || cmd.TTLSeconds > cfg.OverrideMaxTTLSeconds {
		return "", contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-OVR-02", "override ttlSeconds must be between 1 and configured OverrideMaxTTLSeconds")
	}
	if strings.TrimSpace(cmd.Justification) == "" || strings.TrimSpace(cmd.ApprovedBy) == "" {
		return "", contracts.NewDomainError(contracts.DomainErrValidation, "SLO-OVR-03", "justification and verified approver identity are required")
	}
	return approverRole, nil
}

func IsExemptDeploymentType(t contracts.DeploymentType) bool {
	switch t {
	case contracts.DeploymentTypeReliability, contracts.DeploymentTypeHotfix, contracts.DeploymentTypeBugfix, contracts.DeploymentTypeRollback:
		return true
	default:
		return false
	}
}

type BudgetGateInput struct {
	SLO                contracts.SLODefinition
	RemainingBudgetPpm int64
	FreezeActive       bool
	Cmd                contracts.BudgetGateCheckCommand
	Override           *contracts.BudgetOverride
	Now                time.Time
}

func EvaluateBudgetGate(in BudgetGateInput) contracts.BudgetGateDecision {
	if !in.FreezeActive && in.SLO.Status != contracts.SLOStatusFrozen {
		return contracts.BudgetGateDecision{
			Allowed: true, FreezeActive: false, FreezeMode: in.SLO.FreezeMode,
			ReasonCode: "BUDGET_OK", Reason: "error budget available",
			RemainingBudgetPpm: in.RemainingBudgetPpm, SLOID: in.SLO.ID,
		}
	}
	if IsExemptDeploymentType(in.Cmd.DeploymentType) {
		return contracts.BudgetGateDecision{
			Allowed: true, FreezeActive: true, FreezeMode: in.SLO.FreezeMode,
			ReasonCode: "EXEMPT_DEPLOYMENT_TYPE", Reason: "reliability/hotfix/bugfix/rollback deployments permitted during freeze",
			RemainingBudgetPpm: in.RemainingBudgetPpm, SLOID: in.SLO.ID,
		}
	}
	return evaluateFrozenFeatureDeploy(in.SLO, in.RemainingBudgetPpm, in.Cmd, in.Override, in.Now)
}

func evaluateFrozenFeatureDeploy(
	slo contracts.SLODefinition,
	remainingBudgetPpm int64,
	cmd contracts.BudgetGateCheckCommand,
	override *contracts.BudgetOverride,
	now time.Time,
) contracts.BudgetGateDecision {
	if slo.FreezeMode == contracts.FreezeModeAuditOnly {
		return contracts.BudgetGateDecision{
			Allowed: true, FreezeActive: true, FreezeMode: slo.FreezeMode,
			ReasonCode: "FREEZE_AUDIT_ONLY", Reason: "error budget exhausted under AUDIT_ONLY mode",
			RemainingBudgetPpm: remainingBudgetPpm, SLOID: slo.ID,
		}
	}
	if isValidActiveOverride(override, cmd.OverrideToken, now) {
		return contracts.BudgetGateDecision{
			Allowed: true, FreezeActive: true, FreezeMode: slo.FreezeMode,
			ReasonCode: "VP_OVERRIDE_VALID", Reason: "valid VP/Director single-use override token matched",
			RemainingBudgetPpm: remainingBudgetPpm, SLOID: slo.ID, OverrideConsumed: cmd.Enforce,
		}
	}
	return contracts.BudgetGateDecision{
		Allowed: false, FreezeActive: true, FreezeMode: slo.FreezeMode,
		ReasonCode: "ERROR_BUDGET_EXHAUSTED", Reason: "feature deployment blocked by active error budget freeze",
		RemainingBudgetPpm: remainingBudgetPpm, SLOID: slo.ID,
	}
}

func isValidActiveOverride(override *contracts.BudgetOverride, rawToken string, now time.Time) bool {
	if override == nil || override.Status != contracts.OverrideStatusActive {
		return false
	}
	if !override.ExpiresAt.After(now) {
		return false
	}
	return ConstantTimeTokenHashMatch(override.OverrideTokenHash, rawToken)
}
