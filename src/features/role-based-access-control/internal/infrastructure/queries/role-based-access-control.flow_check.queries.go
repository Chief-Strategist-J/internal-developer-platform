/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROLE-BASED-ACCESS-CONTROL FLOW CHECK QUERIES (DC-120)

 1. Role:
    - Declares read-only FLOW_CHECK_* invariant queries verifying cross-row and tenant_ref integrity.
 2. Invariants:
    - Returns violating rows using explicit schema-qualified columns (never COUNT(*) or SELECT *).
    - Zero inline comments below package declaration.
*/
package queries

const (
	FLOW_CHECK_ROLE_BASED_ACCESS_CONTROL_OFFBOARDED_TENANT_ROWS = `SELECT t.tenant_id, t.id, t.subject_id, t.created_at, tr.status
	FROM role_based_access_control.access_grants t
	JOIN role_based_access_control.tenant_ref tr ON tr.tenant_id = t.tenant_id
	WHERE tr.status = 'OFFBOARDED'`
	FLOW_CHECK_ROLE_BASED_ACCESS_CONTROL_TIMESTAMP_ORDER = `SELECT t.tenant_id, t.id, t.subject_id, t.created_at, t.created_at, t.updated_at
	FROM role_based_access_control.access_grants t
	WHERE t.updated_at < t.created_at`
	FLOW_CHECK_ROLE_BASED_ACCESS_CONTROL_OUTBOX_STATE_DATA_DISAGREEMENT = `SELECT id, aggregate_id, event_type, occurred_at, published_at
	FROM role_based_access_control.outbox
	WHERE published_at IS NOT NULL AND published_at < occurred_at`
)
