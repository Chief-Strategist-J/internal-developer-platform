/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROUTING FLOW CHECK QUERIES (DC-120)

 1. Role:
    - Declares read-only FLOW_CHECK_* invariant queries verifying cross-row and tenant_ref integrity.
 2. Invariants:
    - Returns violating rows using explicit schema-qualified columns (never COUNT(*) or SELECT *).
    - Zero inline comments below package declaration.
*/
package queries

const (
	FLOW_CHECK_ROUTING_OFFBOARDED_TENANT_ROWS = `SELECT t.tenant_id, t.id, t.public_id, t.created_at, tr.status
	FROM routing.app_traffic_policies t
	JOIN routing.tenant_ref tr ON tr.tenant_id = t.tenant_id
	WHERE tr.status = 'OFFBOARDED'`
	FLOW_CHECK_ROUTING_TIMESTAMP_ORDER = `SELECT t.tenant_id, t.id, t.public_id, t.created_at, t.created_at, t.updated_at
	FROM routing.app_traffic_policies t
	WHERE t.updated_at < t.created_at`
	FLOW_CHECK_ROUTING_OUTBOX_STATE_DATA_DISAGREEMENT = `SELECT id, tenant_id, aggregate_id, event_type, occurred_at, published_at
	FROM routing.outbox
	WHERE published_at IS NOT NULL AND published_at < occurred_at`
)
