/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL RULES (V.3 role 07, TS-04, DM-90)

 1. Role:
    - Pure decision tables: Tier-0/Tier-1 classification (redaction lives in the redaction rules files).
 2. Decision table (Tier):
    - Tier-0 when the action verb is a privileged verb or the outcome is denied; otherwise Tier-1.
 3. Invariants:
    - No time, env, IO or randomness; same input always yields the same output.
    - Zero inline comments below this header.
*/
package rules

import (
	"strings"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
)

var tier0Verbs = map[string]struct{}{
	"delete":        {},
	"access_secret": {},
	"break_glass":   {},
	"deny":          {},
}

func ClassifyTier(ev contracts.AuditEvent) contracts.Tier {
	if _, ok := tier0Verbs[strings.ToLower(ev.Data.Action.Verb)]; ok {
		return contracts.Tier0
	}
	if strings.ToLower(ev.Data.Outcome.Status) == contracts.OutcomeDenied {
		return contracts.Tier0
	}
	return contracts.Tier1
}
