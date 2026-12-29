/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MESH FLOW CHECK QUERIES (DC-120)

 1. Role:
    - Declares read-only FLOW_CHECK_* invariant queries verifying cross-row and tenant_ref integrity.
 2. Invariants:
    - Returns violating rows using explicit schema-qualified columns (never COUNT(*) or SELECT *).
    - Zero inline comments below package declaration.
*/
package queries

const (
	FLOW_CHECK_MESH_OUTBOX_STATE_DATA_DISAGREEMENT = `SELECT id, tenant_id, aggregate_id, event_type, occurred_at, published_at
	FROM mesh.outbox
	WHERE published_at IS NOT NULL AND published_at < occurred_at`
	FLOW_CHECK_MESH_OUTBOX_ORPHAN_TENANT = `SELECT o.tenant_id, o.id, o.event_type
	FROM mesh.outbox o
	LEFT JOIN mesh.tenant_ref tr ON tr.tenant_id = o.tenant_id
	WHERE tr.tenant_id IS NULL`
)
