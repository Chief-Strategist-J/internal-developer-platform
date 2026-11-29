/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION DOMAIN RULES (V.3 role 07, CA-01, CA-03..CA-15)

1. Purpose:
   - One pure decision function per invariant, each returning zero or more Violations:
       CA-01 reconciles to the invoice        CA-03 rule changes apply from the next period
       CA-04 owner and cost-center labels     CA-05 Pod label limit
       CA-07 requests declared                CA-08 platform and idle rows present
       CA-09 no spend cap on production       CA-10 budget owner, thresholds, notification
       CA-11 statements use the export only   CA-12 billing dataset location and retention lock
       CA-13 export gaps recorded             CA-14 optimiser never deletes data-bearing resources
       CA-15 overruns approved and attributable
   - CA-02 (reproducibility) and the allocation itself live in cost-allocation.allocation.rules.go.
   - EvaluateAllocation composes the run-level checks and decides the statement state.
2. Invariants:
   - Pure deterministic functions; zero IO, clocks, randomness or shared state.
   - Limits and allowed values arrive as arguments (B-1 locations, label limit); nothing is defaulted here.
   - Zero inline comments below this header.
*/

package rules

import (
	"fmt"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
)

func mapToViolation(invariant, code string, severity contracts.ViolationSeverity, message string) contracts.Violation {
	return contracts.Violation{Invariant: invariant, Code: code, Severity: severity, Message: message}
}

func EvaluateReconciliation(allocatedMinor, invoiceMinor int64) []contracts.Violation {
	if allocatedMinor == invoiceMinor {
		return nil
	}
	return []contracts.Violation{mapToViolation("CA-01", "ALLOCATION_DOES_NOT_RECONCILE", contracts.ViolationSeverityBlockPublication,
		fmt.Sprintf("allocated %d differs from invoice %d by %d minor units", allocatedMinor, invoiceMinor, invoiceMinor-allocatedMinor))}
}

func EvaluateRuleChange(change contracts.RuleChange, currentMonth string) []contracts.Violation {
	var out []contracts.Violation
	if change.EffectiveFrom <= currentMonth {
		out = append(out, mapToViolation("CA-03", "RULE_CHANGE_NOT_FROM_NEXT_PERIOD", contracts.ViolationSeverityBlockPublication,
			fmt.Sprintf("rule %s effective %s must start after the current period %s", change.Version, change.EffectiveFrom, currentMonth)))
	}
	if change.Approval.Approver == "" || change.Approval.Reference == "" {
		out = append(out, mapToViolation("CA-15", "RULE_CHANGE_UNAPPROVED", contracts.ViolationSeverityTicket,
			"a rule change needs an attributable approval"))
	}
	return out
}

func EvaluateUnlabelled(lines []contracts.StatementLine) []contracts.Violation {
	count := 0
	for _, line := range lines {
		if line.Kind == contracts.LineKindUnlabelled {
			count++
		}
	}
	if count == 0 {
		return nil
	}
	return []contracts.Violation{mapToViolation("CA-04", "UNLABELLED_SPEND", contracts.ViolationSeverityTicket,
		fmt.Sprintf("%d statement lines lack owner and cost-center labels from the catalog and are held in the platform cost center", count))}
}

func EvaluateLabelLimit(labelCount, maxLabels int) []contracts.Violation {
	if labelCount <= maxLabels {
		return nil
	}
	return []contracts.Violation{mapToViolation("CA-05", "TOO_MANY_POD_LABELS", contracts.ViolationSeverityTicket,
		fmt.Sprintf("%d labels exceed the limit of %d; billing drops all labels of such a Pod", labelCount, maxLabels))}
}

func EvaluateRequestsDeclared(requests []contracts.NamespaceRequests) []contracts.Violation {
	missing := 0
	for _, request := range requests {
		if request.Weight <= 0 {
			missing++
		}
	}
	if missing == 0 {
		return nil
	}
	return []contracts.Violation{mapToViolation("CA-07", "NAMESPACE_WITHOUT_REQUESTS", contracts.ViolationSeverityTicket,
		fmt.Sprintf("%d namespaces declare no requests; their node share is invisible and lands in idle", missing))}
}

func EvaluateSharedLines(lines []contracts.StatementLine) []contracts.Violation {
	var out []contracts.Violation
	has := map[contracts.LineKind]bool{}
	for _, line := range lines {
		has[line.Kind] = true
	}
	for _, kind := range []contracts.LineKind{contracts.LineKindPlatform, contracts.LineKindIdle} {
		if !has[kind] {
			out = append(out, mapToViolation("CA-08", "SHARED_ROW_MISSING", contracts.ViolationSeverityBlockPublication,
				fmt.Sprintf("statement lacks its own %s row", kind)))
		}
	}
	return out
}

func EvaluateSource(source contracts.SourceKind) []contracts.Violation {
	if source == contracts.SourceKindExport {
		return nil
	}
	return []contracts.Violation{mapToViolation("CA-11", "STATEMENT_FROM_ESTIMATE", contracts.ViolationSeverityBlockPublication,
		"a statement must be built from the billing export, never from an estimate")}
}

func EvaluateExportGaps(gapDays []string) []contracts.Violation {
	if len(gapDays) == 0 {
		return nil
	}
	return []contracts.Violation{mapToViolation("CA-13", "EXPORT_GAP_RECORDED", contracts.ViolationSeverityTicket,
		fmt.Sprintf("%d days have no export rows; affected statements are provisional", len(gapDays)))}
}

func EvaluateBudgetPolicy(budget contracts.Budget) []contracts.Violation {
	var out []contracts.Violation
	if budget.SpendCap && budget.Environment == contracts.EnvironmentProduction {
		out = append(out, mapToViolation("CA-09", "SPEND_CAP_ON_PRODUCTION", contracts.ViolationSeverityPage,
			"a spend-cap budget on a production project can pause a citizen-facing service"))
	}
	if budget.Owner == "" || len(budget.ThresholdsBasis) == 0 || budget.NotificationChannel == "" {
		out = append(out, mapToViolation("CA-10", "BUDGET_INCOMPLETE", contracts.ViolationSeverityTicket,
			"a budget needs an owner, thresholds and a routed notification channel"))
	}
	if budget.OverrunMinor > 0 && (budget.OverrunApproval.Approver == "" || budget.OverrunApproval.Reference == "") {
		out = append(out, mapToViolation("CA-15", "OVERRUN_UNAPPROVED", contracts.ViolationSeverityTicket,
			"a budget overrun needs an attributable approval"))
	}
	return out
}

func EvaluateExportDataset(dataset contracts.ExportDataset, allowedLocations []string) []contracts.Violation {
	var out []contracts.Violation
	if !containsValue(allowedLocations, dataset.Location) {
		out = append(out, mapToViolation("CA-12", "DATASET_LOCATION_NOT_ALLOWED", contracts.ViolationSeverityPage,
			fmt.Sprintf("billing dataset location %q is not an allowed location", dataset.Location)))
	}
	if !dataset.RetentionLocked {
		out = append(out, mapToViolation("CA-12", "DATASET_RETENTION_NOT_LOCKED", contracts.ViolationSeverityPage,
			"billing dataset retention must be locked"))
	}
	return out
}

func EvaluateOptimiserAction(action contracts.OptimiserAction) []contracts.Violation {
	if action.Kind == contracts.OptimiserActionDelete && action.DataBearing {
		return []contracts.Violation{mapToViolation("CA-14", "OPTIMISER_DELETES_DATA_BEARING", contracts.ViolationSeverityPage,
			fmt.Sprintf("optimiser must not delete data-bearing resource %s; open a pull request instead", action.ResourceID))}
	}
	return nil
}

func evaluateStateFromViolations(violations []contracts.Violation, gapDays []string) contracts.StatementState {
	for _, violation := range violations {
		if violation.Severity == contracts.ViolationSeverityBlockPublication {
			return contracts.StatementStateBlocked
		}
	}
	if len(gapDays) > 0 {
		return contracts.StatementStateProvisional
	}
	return contracts.StatementStateReconciled
}

func EvaluateAllocation(input contracts.AllocationInput) contracts.Allocation {
	rule, found := SelectRuleSet(input.RuleSets, input.InvoiceMonth)
	lines := AllocateLines(input, rule)
	allocated := EvaluateAllocatedTotal(lines)
	violations := make([]contracts.Violation, 0)
	if !found {
		violations = append(violations, mapToViolation("CA-03", "NO_RULE_SET_EFFECTIVE", contracts.ViolationSeverityBlockPublication,
			fmt.Sprintf("no rule set is effective for invoice month %s", input.InvoiceMonth)))
	}
	violations = append(violations, EvaluateReconciliation(allocated, input.Invoice.NetMinor)...)
	violations = append(violations, EvaluateSource(input.Source)...)
	violations = append(violations, EvaluateSharedLines(lines)...)
	violations = append(violations, EvaluateUnlabelled(lines)...)
	violations = append(violations, EvaluateRequestsDeclared(input.Requests)...)
	violations = append(violations, EvaluateExportGaps(input.ExportGapDays)...)
	return contracts.Allocation{RunID: input.RunID, InvoiceMonth: input.InvoiceMonth, RuleVersion: rule.Version,
		State: evaluateStateFromViolations(violations, input.ExportGapDays), Lines: lines, AllocatedMinor: allocated,
		InvoiceMinor: input.Invoice.NetMinor, DifferenceMinor: input.Invoice.NetMinor - allocated,
		Currency: input.Invoice.Currency, Violations: violations, InputsHash: EvaluateInputsHash(input)}
}
