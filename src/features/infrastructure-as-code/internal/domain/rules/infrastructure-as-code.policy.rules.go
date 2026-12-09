/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE PLAN POLICY RULES (V.3 role 07, sub-rules per Invariant B)

1. Purpose:
   - Step 4 POLICY ON PLAN JSON: data-destructive classification (IAC-01), public exposure, customer-key encryption,
     required tags (IAC-08), allowed regions, IAM wildcards/admin/primitive roles, stack scope (IAC-05),
     catalog-only resource types (IAC-06) and import-must-be-clean.
2. Invariants:
   - Every rule looks at the resolved plan, never at tenant input; the result is the union of all violations (no short-circuit).
   - Pure: zero clock reads, zero IO, zero inline comments below this header.
*/

package rules

import (
	"strings"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

const (
	RuleData       = "IAC-01"
	RulePublic     = "IAC-PUBLIC"
	RuleEncryption = "IAC-02"
	RuleTags       = "IAC-08"
	RuleIAM        = "IAC-IAM"
	RuleImport     = "IAC-IMPORT"
	RuleDeletion   = "EC-C01"
)

func isNoop(r contracts.PlannedResource) bool {
	return len(r.Actions) == 0 || (len(r.Actions) == 1 && r.Actions[0] == contracts.ActionNoop)
}

func hasAction(r contracts.PlannedResource, action string) bool {
	return Contains(r.Actions, action)
}

func destroys(r contracts.PlannedResource) bool {
	return hasAction(r, contracts.ActionDelete) || hasAction(r, contracts.ActionReplace)
}

func violation(rule string, r contracts.PlannedResource, detail string) contracts.Violation {
	return contracts.Violation{Rule: rule, Address: r.Address, Detail: detail}
}

func checkExposure(p contracts.Policy, r contracts.PlannedResource) []contracts.Violation {
	var out []contracts.Violation
	if r.Public {
		out = append(out, violation(RulePublic, r, "public exposure"))
	}
	for _, cidr := range r.CIDRs {
		if Contains(p.OpenCIDRs, cidr) {
			out = append(out, violation(RulePublic, r, "open CIDR "+cidr))
		}
	}
	if Contains(p.EncryptedTypes, r.Type) && !hasAction(r, contracts.ActionDelete) && r.KeyLabel != p.CustomerKeyLabel {
		out = append(out, violation(RuleEncryption, r, "customer-managed key required"))
	}
	return out
}

func checkTags(p contracts.Policy, run contracts.Run, r contracts.PlannedResource) []contracts.Violation {
	expected := map[string]string{"env": run.Env, "tenant": run.TenantID, "request-id": run.PublicID}
	var out []contracts.Violation
	if hasAction(r, contracts.ActionDelete) {
		return out
	}
	for _, tag := range p.RequiredTags {
		value := strings.TrimSpace(r.Tags[tag])
		if want, fixed := expected[tag]; value == "" || (fixed && value != want) {
			out = append(out, violation(RuleTags, r, "tag "+tag+" missing or wrong"))
		}
	}
	return out
}

func wildcard(p contracts.Policy, v string) bool {
	for _, token := range p.WildcardTokens {
		if v == token || strings.HasSuffix(v, ":"+token) {
			return true
		}
	}
	return false
}

func checkIAM(p contracts.Policy, r contracts.PlannedResource) []contracts.Violation {
	var out []contracts.Violation
	for _, v := range append(append([]string{}, r.IAMActions...), r.IAMTargets...) {
		if wildcard(p, v) {
			out = append(out, violation(RuleIAM, r, "wildcard "+v))
		}
	}
	for _, role := range r.IAMRoles {
		if Contains(p.PrimitiveRoles, role) || Contains(p.AdminPolicies, role) {
			out = append(out, violation(RuleIAM, r, "admin or primitive role "+role))
		}
	}
	return out
}

func checkPlacement(p contracts.Policy, run contracts.Run, m contracts.Module, doc contracts.PlanDoc, r contracts.PlannedResource) []contracts.Violation {
	var out []contracts.Violation
	if r.Region != "" && !Contains(p.Regions[run.Cloud], r.Region) {
		out = append(out, violation(RuleRegion, r, "region "+r.Region+" is not allowed"))
	}
	if doc.Scope == "" || r.Scope != doc.Scope {
		out = append(out, violation(RuleScope, r, "resource is outside this stack's account or project"))
	}
	if !Contains(m.AllowedTypes, r.Type) && !Contains(p.IAMTypes, r.Type) {
		out = append(out, violation(RuleInputs, r, "resource type is not part of the module"))
	}
	if run.Operation == contracts.OpImport && !isNoop(r) {
		out = append(out, violation(RuleImport, r, "import must not change the resource"))
	}
	return out
}

func checkData(p contracts.Policy, r contracts.PlannedResource) (bool, []contracts.Violation) {
	if !Contains(p.DataTypes, r.Type) {
		return false, nil
	}
	if destroys(r) {
		return true, nil
	}
	if !isNoop(r) && !r.Deletion {
		return false, []contracts.Violation{violation(RuleDeletion, r, "deletion protection required on data-bearing resources")}
	}
	return false, nil
}

func EvaluatePlan(p contracts.Policy, run contracts.Run, m contracts.Module, doc contracts.PlanDoc) contracts.PolicyResult {
	res := contracts.PolicyResult{Violations: []contracts.Violation{}}
	for _, r := range doc.Resources {
		res.Violations = append(res.Violations, checkPlacement(p, run, m, doc, r)...)
		res.Violations = append(res.Violations, checkExposure(p, r)...)
		res.Violations = append(res.Violations, checkTags(p, run, r)...)
		res.Violations = append(res.Violations, checkIAM(p, r)...)
		destructive, dataViolations := checkData(p, r)
		res.DataDestructive = res.DataDestructive || destructive
		res.Violations = append(res.Violations, dataViolations...)
		res.IAMChange = res.IAMChange || (Contains(p.IAMTypes, r.Type) && !isNoop(r))
	}
	res.Pass = len(res.Violations) == 0
	return res
}

func Summarize(doc contracts.PlanDoc) contracts.PlanSummary {
	s := contracts.PlanSummary{Doc: doc}
	for _, r := range doc.Resources {
		switch {
		case hasAction(r, contracts.ActionReplace):
			s.Replace++
		case hasAction(r, contracts.ActionDelete):
			s.Destroy++
		case hasAction(r, contracts.ActionCreate):
			s.Add++
		case hasAction(r, contracts.ActionUpdate):
			s.Change++
		}
	}
	return s
}
