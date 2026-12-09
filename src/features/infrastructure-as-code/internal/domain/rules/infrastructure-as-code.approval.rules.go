/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE APPROVAL RULES (V.3 role 07, sub-rules per Invariant B)

1. Purpose:
   - Step 6 APPROVE: change classification, required approver roles per class, hash-bound approvals,
     requester separation, distinct approvers and plan freshness (IAC-01, IAC-07, IAC-09).
2. Invariants:
   - Approver identity comes only from the verified principal; unresolved roles fail closed.
   - Approvals are bound to the plan hash and are void once the plan is older than the configured maximum age.
   - Zero clock reads, zero IO, zero inline comments below this header.
*/

package rules

import (
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func ClassifyChange(pol contracts.PolicyResult, cost contracts.CostResult) string {
	switch {
	case pol.DataDestructive:
		return contracts.ClassDataDestructive
	case pol.IAMChange:
		return contracts.ClassIAM
	case cost.OverBudget || cost.OverThreshold:
		return contracts.ClassCost
	}
	return contracts.ClassNormal
}

func dataRoles(p contracts.Policy) []string {
	roles := []string{p.DataOwnerRole, p.SecurityRole}
	for len(roles) < p.DataApprovers {
		roles = append(roles, p.SecurityRole)
	}
	return roles
}

func RequiredRoles(p contracts.Policy, pol contracts.PolicyResult, cost contracts.CostResult) []string {
	var roles []string
	if pol.DataDestructive {
		roles = append(roles, dataRoles(p)...)
	}
	if pol.IAMChange && !pol.DataDestructive {
		roles = append(roles, p.SecurityRole)
	}
	if cost.OverBudget || cost.OverThreshold {
		roles = append(roles, p.BudgetRole)
	}
	if len(roles) == 0 {
		roles = append(roles, p.TenantOwnerRole)
	}
	return roles
}

func PlanFresh(p contracts.Policy, run contracts.Run, now time.Time) bool {
	return !run.PlannedAt.IsZero() && now.Sub(run.PlannedAt) <= p.PlanMaxAge
}

func ApprovalExpired(p contracts.Policy, run contracts.Run, now time.Time) bool {
	return now.Sub(run.CreatedAt) > p.ApprovalTimeout
}

func filled(run contracts.Run, role string) int {
	n := 0
	for _, a := range run.Approvals {
		if a.Role == role {
			n++
		}
	}
	return n
}

func wanted(run contracts.Run, role string) int {
	n := 0
	for _, r := range run.RequiredApprovals {
		if r == role {
			n++
		}
	}
	return n
}

func OpenRoleFor(run contracts.Run, roles []string) (string, bool) {
	for _, role := range roles {
		if role != "" && wanted(run, role) > filled(run, role) {
			return role, true
		}
	}
	return "", false
}

func selfApprovalAllowed(p contracts.Policy, run contracts.Run, role string) bool {
	return p.NormalSelf && run.ChangeClass == contracts.ClassNormal && role == p.TenantOwnerRole
}

func ApplyApproval(p contracts.Policy, run contracts.Run, who contracts.Principal, planHash string, now time.Time) (contracts.Run, error) {
	if who.ID == "" || who.TenantID != run.TenantID {
		return run, sharederrors.NewForbiddenError("approver principal is missing or belongs to another tenant")
	}
	if run.Status != contracts.StatusAwaitingApproval || !PlanFresh(p, run, now) {
		return run, sharederrors.NewConflictError("run is not awaiting approval or its plan is stale; wait for the re-plan")
	}
	if planHash != run.PlanHash {
		return run, sharederrors.NewConflictError("approval plan hash does not match the current plan")
	}
	role, ok := OpenRoleFor(run, who.Roles)
	if !ok {
		return run, sharederrors.NewForbiddenError("principal holds no role that is still required for this change class")
	}
	return appendApproval(p, run, who, role, now)
}

func appendApproval(p contracts.Policy, run contracts.Run, who contracts.Principal, role string, now time.Time) (contracts.Run, error) {
	for _, a := range run.Approvals {
		if a.ApproverID == who.ID {
			return run, sharederrors.NewConflictError("approver has already approved this run")
		}
	}
	if who.ID == run.RequesterID && !selfApprovalAllowed(p, run, role) {
		return run, sharederrors.NewRuleViolationError(RuleApproval, "the requester may not approve this change class")
	}
	run.Approvals = append(append([]contracts.Approval{}, run.Approvals...), contracts.Approval{ApproverID: who.ID, Role: role, PlanHash: run.PlanHash, At: now})
	return run, nil
}

func ApprovalsSatisfied(run contracts.Run) bool {
	if len(run.RequiredApprovals) == 0 || len(run.Approvals) < len(run.RequiredApprovals) {
		return false
	}
	for _, role := range run.RequiredApprovals {
		if filled(run, role) < wanted(run, role) {
			return false
		}
	}
	return true
}

func HasRole(who contracts.Principal, role string) bool {
	return role != "" && Contains(who.Roles, role)
}
