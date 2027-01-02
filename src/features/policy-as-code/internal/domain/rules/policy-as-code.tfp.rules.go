/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY-AS-CODE TFP EVALUATION RULES (G-11, BL-03)

 1. Role:
    - Pure deterministic evaluation of active TFP policies (DENY, WARN, AUDIT) against a Terraform plan.
 2. Invariants:
    - No time.Now, os, or I/O imports; every function <= 28 lines; <= 5 parameters.
    - Zero inline comments below this header.
*/
package rules

import (
	"regexp"
	"slices"
	"strings"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var tfpPlanIDRe = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

func ValidateTFPPlanID(planID string) error {
	if !tfpPlanIDRe.MatchString(strings.TrimSpace(planID)) {
		return sharedErrors.NewValidationError("planId must match ^[A-Za-z0-9._:-]{1,128}$").At("planId")
	}
	return nil
}

func EvaluateTFPPolicies(plan contracts.TerraformPlanInput, policies []contracts.PolicyRecord) ([]contracts.PolicyCheckResultItem, string) {
	items := []contracts.PolicyCheckResultItem{}
	hasFail := false
	hasWarn := false
	for _, p := range policies {
		if !appliesToTier(plan.Environment, p.AppliesToTiers) {
			continue
		}
		item := evaluateSingleTFPPolicy(forProviders(plan, p.AppliesToProviders), p)
		items = append(items, item)
		if item.Blocking {
			hasFail = true
		} else if item.Outcome == "WARN" || item.Outcome == "FAIL" {
			hasWarn = true
		}
	}
	return items, summarizeTFPStatus(hasFail, hasWarn)
}

var knownTiers = []string{"DEV", "STAGING", "PROD", "SANDBOX"}

// An unrecognised environment name is checked rather than skipped.
func appliesToTier(environment string, tiers []string) bool {
	tier := strings.ToUpper(strings.TrimSpace(environment))
	return len(tiers) == 0 || !slices.Contains(knownTiers, tier) || slices.Contains(tiers, tier)
}

// forProviders drops resources of a cloud the policy does not cover; other resources are still checked.
func forProviders(plan contracts.TerraformPlanInput, providers []string) contracts.TerraformPlanInput {
	if len(providers) == 0 {
		return plan
	}
	kept := make([]contracts.TerraformPlanResourceInput, 0, len(plan.Resources))
	for _, r := range plan.Resources {
		cloud := ""
		switch {
		case strings.HasPrefix(r.ResourceType, "aws_"):
			cloud = "AWS"
		case strings.HasPrefix(r.ResourceType, "google_"):
			cloud = "GCP"
		}
		if cloud == "" || slices.Contains(providers, cloud) {
			kept = append(kept, r)
		}
	}
	plan.Resources = kept
	return plan
}

func summarizeTFPStatus(hasFail, hasWarn bool) string {
	if hasFail {
		return "FAILED"
	}
	if hasWarn {
		return "WARNED"
	}
	return "PASSED"
}

func evaluateSingleTFPPolicy(plan contracts.TerraformPlanInput, pol contracts.PolicyRecord) contracts.PolicyCheckResultItem {
	violated, addr, msg := matchTFPExpression(plan, pol.RuleExpression)
	outcome := "PASS"
	blocking := false
	if violated {
		outcome = mapViolationOutcome(string(pol.LifecycleState))
		blocking = string(pol.LifecycleState) == "DENY"
	}
	if msg == "" {
		msg = "policy satisfied"
	}
	ver := pol.Version
	if ver < 1 {
		ver = 1
	}
	return contracts.PolicyCheckResultItem{
		PolicyID: pol.PublicID, PolicyName: clipPolicyString(pol.Name, 128), PolicyVersion: ver,
		LifecycleState: string(pol.LifecycleState), Severity: mapPolicySeverityEnum(string(pol.Severity)),
		Outcome: outcome, Blocking: blocking, ResourceAddress: addr, Message: clipPolicyString(msg, 512),
	}
}

func mapViolationOutcome(state string) string {
	if state == "WARN" || state == "AUDIT" {
		return "WARN"
	}
	return "FAIL"
}

func mapPolicySeverityEnum(s string) string {
	switch strings.ToUpper(s) {
	case "CRITICAL", "HIGH", "MEDIUM", "ADVISORY":
		return strings.ToUpper(s)
	case "LOW":
		return "ADVISORY"
	default:
		return "MEDIUM"
	}
}

func matchTFPExpression(plan contracts.TerraformPlanInput, expr string) (bool, string, string) {
	lower := strings.ToLower(expr)
	for _, res := range plan.Resources {
		if reason := checkResourceViolation(res, lower); reason != "" {
			return true, res.Address, reason
		}
	}
	return false, "", ""
}

func checkResourceViolation(res contracts.TerraformPlanResourceInput, lowerExpr string) string {
	if strings.Contains(lowerExpr, "public_ssh") && res.Attributes["cidr_blocks"] == "0.0.0.0/0" && res.Attributes["from_port"] == "22" {
		return "public SSH ingress 0.0.0.0/0 on port 22 violates policy"
	}
	if strings.Contains(lowerExpr, "encrypt") && res.Attributes["encrypted"] == "false" {
		return "unencrypted resource violates encryption requirement"
	}
	if strings.Contains(lowerExpr, "destroy_db") && strings.EqualFold(res.Action, "delete") && strings.Contains(res.ResourceType, "db_") {
		return "database destruction requires policy exemption"
	}
	return ""
}

func clipPolicyString(s string, maxLen int) string {
	if len(s) > maxLen {
		return s[:maxLen]
	}
	return s
}
