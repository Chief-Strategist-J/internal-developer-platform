/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUDIT OUTBOX AND PLAN LIMIT QUERIES (V.3 role 12, DM-22, DAT-002.29)

 1. Role:
    - Writes the audit row of a change, relays it, and serialises the creates that share a limit.
 2. Invariants:
    - Only the relay read runs as the platform worker. Zero inline comments below this header.
*/
package queries

const (
	LimitLock   = `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`
	RegionCount = `SELECT COUNT(*) FROM centralized_observability.probe_regions WHERE tenant_id = $1`
	PageCount   = `SELECT COUNT(*) FROM centralized_observability.status_pages WHERE tenant_id = $1`

	AuditOutboxInsert = `INSERT INTO centralized_observability.audit_outbox (tenant_id, id, actor_id, verb, target_type, target_id)
	VALUES ($1, $2, $3, $4, $5, $6)`

	AuditRelayReadScope  = `SET LOCAL ROLE svc_platform_worker; SELECT set_config('app.statement_scope', 'platform', true), set_config('app.current_tenant_id', '', true)`
	AuditRelayResetScope = `RESET ROLE`
	AuditRelaySelect     = `SELECT id::text, tenant_id, verb, target_id, jsonb_build_object('actorId', actor_id, 'targetType', target_type)::text,
	occurred_at, headers::text FROM centralized_observability.audit_outbox
	WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1)
	ORDER BY attempts, occurred_at, id LIMIT $1`
	AuditRelayTenantScope = `SELECT set_config('role', 'svc_centralized_observability', true), set_config('app.current_tenant_id', $1, true)`
	AuditRelayMark        = `UPDATE centralized_observability.audit_outbox SET published_at = now() WHERE tenant_id = $1 AND id::text = $2`
	AuditRelayFail        = `UPDATE centralized_observability.audit_outbox SET attempts = attempts + 1 WHERE tenant_id = $1 AND id::text = $2 RETURNING attempts`
)
