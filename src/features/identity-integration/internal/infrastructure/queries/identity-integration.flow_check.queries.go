/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY-INTEGRATION FLOW CHECK QUERIES (DC-120)

 1. Role:
    - Declares read-only FLOW_CHECK_* invariant queries verifying cross-row and tenant_ref integrity.
 2. Invariants:
    - Returns violating rows using explicit schema-qualified columns (never COUNT(*) or SELECT *).
    - Zero inline comments below package declaration.
*/
package queries

const (
	FLOW_CHECK_IDENTITY_INTEGRATION_OFFBOARDED_TENANT_ROWS = `SELECT t.tenant_id, t.id, t.public_id, t.created_at, tr.status
	FROM identity_integration.identity_audit_events t
	JOIN identity_integration.tenant_ref tr ON tr.tenant_id = t.tenant_id
	WHERE tr.status = 'OFFBOARDED'`
	FLOW_CHECK_IDENTITY_INTEGRATION_OUTBOX_ORPHAN_TENANT = `SELECT o.tenant_id, o.id
	FROM identity_integration.identity_outbox o
	LEFT JOIN identity_integration.tenant_ref tr ON tr.tenant_id = o.tenant_id
	WHERE tr.tenant_id IS NULL`
)
