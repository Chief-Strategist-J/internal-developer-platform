/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT-STRATEGIES FLOW CHECK QUERIES (DC-120)

 1. Role:
    - Declares read-only FLOW_CHECK_* invariant queries verifying cross-row and tenant_ref integrity.
 2. Invariants:
    - Returns violating rows using explicit schema-qualified columns (never COUNT(*) or SELECT *).
    - Zero inline comments below package declaration.
*/
package queries

const (
	FLOW_CHECK_DEPLOYMENT_STRATEGIES_OFFBOARDED_TENANT_ROWS = `SELECT t.tenant_id, t.id, t.public_id, t.created_at, tr.status
	FROM deployment_strategies.rollout_analysis_runs t
	JOIN deployment_strategies.tenant_ref tr ON tr.tenant_id = t.tenant_id
	WHERE tr.status = 'OFFBOARDED'`
	FLOW_CHECK_DEPLOYMENT_STRATEGIES_OUTBOX_STATE_DATA_DISAGREEMENT = `SELECT id, aggregate_id, event_type, occurred_at, published_at
	FROM deployment_strategies.outbox
	WHERE published_at IS NOT NULL AND published_at < occurred_at`
)
