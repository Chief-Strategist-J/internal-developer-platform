/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY LOKI QUERIES (V.3 role 12, Invariant D)

 1. Role:
    - Builds the LogQL query for a log search from typed filters.
 2. Invariants:
    - The tenant_id matcher is always first; every value is quoted, so no filter can add or override a matcher (logs P0-02).
    - Callers never supply LogQL.
    - Zero inline comments below this header.
*/
package queries

import (
	"regexp"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

const (
	labelTenant  = "tenant_id"
	labelService = "service_name"
	labelLevel   = "level"
	labelNS      = "k8s_namespace_name"
)

func FlowSelectLogsByTenant(q contracts.LogQuery) string {
	matchers := []string{labelTenant + "=" + strconv.Quote(q.TenantID)}
	if q.Service != "" {
		matchers = append(matchers, labelService+"="+strconv.Quote(q.Service))
	}
	if q.Namespace != "" {
		matchers = append(matchers, labelNS+"="+strconv.Quote(q.Namespace))
	}
	if q.Level != "" {
		matchers = append(matchers, labelLevel+"=~"+strconv.Quote("(?i)"+regexp.QuoteMeta(q.Level)))
	}
	query := "{" + strings.Join(matchers, ",") + "}"
	for _, needle := range []string{q.TraceID, q.Contains} {
		if needle != "" {
			query += " |= " + strconv.Quote(needle)
		}
	}
	return query
}
