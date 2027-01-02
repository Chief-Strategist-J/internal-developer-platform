/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT HISTORY QUERIES (V.3 role 12)

 1. Role:
    - The evaluation ledger of one SLO, newest first.
 2. Invariants:
    - Bound to tenant and SLO; the id breaks equal timestamps. Zero inline comments below this header.
*/
package queries

const FlowListEvaluationsBySLO = `
SELECT e.tenant_id, e.id, e.public_id, e.slo_id, e.service_name, e.total_requests, e.consumed_errors,
       e.allowable_errors, e.sli_ppm, e.remaining_budget_ppm, e.long_1h_burn_milli, e.short_5m_burn_milli,
       e.long_6h_burn_milli, e.short_30m_burn_milli, e.slow_long_burn_milli, e.slow_short_burn_milli,
       e.low_volume_deferred, e.budget_state, e.burn_classification, e.evaluated_at, e.created_at
FROM slo_management.slo_evaluations e
WHERE e.tenant_id = $1 AND e.slo_id = $2
  AND ($3 = '' OR (e.evaluated_at, e.id) < (SELECT c.evaluated_at, c.id FROM slo_management.slo_evaluations c WHERE c.tenant_id = $1 AND c.public_id = $3))
ORDER BY e.evaluated_at DESC, e.id DESC
LIMIT $4`
