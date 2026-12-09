/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE STATE AND DRIFT RULES (V.3 role 07, sub-rules per Invariant B)

1. Purpose:
   - State write-safety checks after apply (IAC-02, EC-C06), drift classification by writer, security relevance and data
     sensitivity, unmanaged-resource handling and drift resolution permissions.
2. Invariants:
   - A corrupt, empty or lineage-changed state pages and freezes; it never rebuilds state from scratch.
   - Data-bearing drift is never auto-reverted; unknown principals freeze the stack.
   - Pure: zero clock reads (time is passed in), zero IO, zero inline comments below this header.
*/

package rules

import (
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	TreatFreeze       = "SEV_SECURITY_FREEZE"
	TreatInvestigate  = "INVESTIGATE_PIPELINE"
	TreatIgnoreRule   = "IGNORE_RULE_OR_MODULE_UPDATE"
	TreatIncident     = "CHECK_INCIDENT_RECORD"
	TreatRevertSec    = "REVERT_AFTER_REVIEW"
	TreatOwnerDecides = "OWNER_DECIDES"
	TreatDataReview   = "DATA_OWNER_REVIEW"
	TreatImport       = "IMPORT"
	TreatQuarantine   = "QUARANTINE_REPORT"
	TreatRename       = "RENAME_GENERATED_NAME"
	RuleDrift         = "IAC-DRIFT"
)

func CheckState(p contracts.Policy, prev, next contracts.StateMeta, planDestroys int) contracts.StateVerdict {
	switch {
	case !next.Valid || next.Hash == "":
		return contracts.StateVerdict{Restore: true, Page: true, Reason: "state unreadable or empty"}
	case prev.Lineage != "" && next.Lineage != prev.Lineage:
		return contracts.StateVerdict{Page: true, Reason: "state lineage changed"}
	case next.Serial < prev.Serial:
		return contracts.StateVerdict{Restore: true, Page: true, Reason: "state serial moved backwards"}
	case prev.ResourceCount-next.ResourceCount > p.StateMaxDrop+planDestroys:
		return contracts.StateVerdict{Page: true, Reason: "resource count dropped without matching destroys"}
	}
	return contracts.StateVerdict{}
}

func ClassifyDrift(p contracts.Policy, c contracts.DriftChange, now time.Time) (string, time.Time) {
	due := now.Add(p.DriftSLA)
	if c.Security {
		due = now.Add(p.DriftSecuritySLA)
	}
	switch {
	case c.WriterKind == contracts.WriterUnknown || c.WriterKind == "":
		return TreatFreeze, due
	case c.DataBearing:
		return TreatDataReview, due
	case c.Security:
		return TreatRevertSec, due
	}
	return writerTreatment(c.WriterKind), due
}

func writerTreatment(kind string) string {
	switch kind {
	case contracts.WriterPlatform:
		return TreatInvestigate
	case contracts.WriterService:
		return TreatIgnoreRule
	case contracts.WriterHuman:
		return TreatIncident
	}
	return TreatOwnerDecides
}

func ClassifyUnmanaged(u contracts.Unmanaged) string {
	switch {
	case !u.InOurAccount:
		return TreatRename
	case u.OwnerKnown:
		return TreatImport
	}
	return TreatQuarantine
}

func ResolveAllowed(p contracts.Policy, f contracts.DriftFinding, action string, who contracts.Principal) error {
	if f.Status != contracts.DriftOpen {
		return sharederrors.NewConflictError("drift finding is already resolved")
	}
	switch {
	case f.Treatment == TreatFreeze && !HasRole(who, p.SecurityRole):
		return sharederrors.NewForbiddenError("unknown-principal drift requires the security role")
	case f.DataBearing && action == contracts.ResolveRevert && !HasRole(who, p.DataOwnerRole):
		return sharederrors.NewForbiddenError("reverting data-bearing drift requires the data owner role")
	case action == contracts.ResolveImport && f.Treatment != TreatImport:
		return sharederrors.NewRuleViolationError(RuleDrift, "only owner-known unmanaged resources may be imported")
	case f.Kind == contracts.DriftUnmanaged && action != contracts.ResolveImport:
		return sharederrors.NewRuleViolationError(RuleDrift, "unmanaged resources can only be imported")
	}
	return nil
}
