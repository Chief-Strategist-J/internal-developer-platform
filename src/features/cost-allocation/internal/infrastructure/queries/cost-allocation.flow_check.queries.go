/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST-ALLOCATION FLOW CHECK QUERIES (DC-120)

 1. Role:
    - Declares read-only FLOW_CHECK_* invariant queries verifying cross-row and tenant_ref integrity.
 2. Invariants:
    - Returns violating rows using explicit schema-qualified columns (never COUNT(*) or SELECT *).
    - Zero inline comments below package declaration.
*/
package queries

const (
	FLOW_CHECK_COST_ALLOCATION_OFFBOARDED_TENANT_ROWS = `SELECT t.tenant_id, t.id, t.public_id, t.created_at, tr.status
	FROM cost_allocation.allocation_runs t
	JOIN cost_allocation.tenant_ref tr ON tr.tenant_id = t.tenant_id
	WHERE tr.status = 'OFFBOARDED'`
	FLOW_CHECK_COST_ALLOCATION_TIMESTAMP_ORDER = `SELECT t.tenant_id, t.id, t.public_id, t.created_at, t.created_at, t.updated_at
	FROM cost_allocation.allocation_runs t
	WHERE t.updated_at < t.created_at`
	FLOW_CHECK_COST_ALLOCATION_OUTBOX_STATE_DATA_DISAGREEMENT = `SELECT id, tenant_id, aggregate_id, event_type, occurred_at, published_at, attempts
	FROM cost_allocation.outbox
	WHERE published_at IS NOT NULL AND published_at < occurred_at`
)
