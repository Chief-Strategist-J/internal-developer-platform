/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL SQL QUERIES (V.3 role 12, D-07)

 1. Role:
    - The only place SQL text lives. All tables are schema-qualified because the caller transaction may use another search_path.
 2. Invariants:
    - audit_events is insert/select only; audit_outbox is tenant insert/select plus relay published_at and relay_attempts updates; only audit_outbox_prune deletes published rows.
    - Zero inline comments below this header.
*/
package queries

const (
	FlowSetCurrentTenantIfUnset = `SELECT set_config('app.current_tenant_id', $1, true)
	WHERE COALESCE(current_setting('app.current_tenant_id', true), '') = ''`

	FlowInsertAuditOutbox = `INSERT INTO platform_audit_trail.audit_outbox
	(id, tenant_id, aggregate_type, aggregate_id, event_type, schema_version, tier, payload, headers, occurred_at, occurred_at_ns)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9::jsonb, $10, $11)`

	FlowClaimPendingAuditOutbox = `SELECT id, tenant_id, event_type, tier, payload::text, headers::text, occurred_at_ns
	FROM platform_audit_trail.audit_outbox
	WHERE published_at IS NULL
	ORDER BY relay_attempts, occurred_at, id
	LIMIT $1
	FOR UPDATE SKIP LOCKED`

	FlowMarkAuditOutboxFailed = `UPDATE platform_audit_trail.audit_outbox
	SET relay_attempts = relay_attempts + 1
	WHERE tenant_id = $1 AND id = $2 AND published_at IS NULL`

	FlowRelaySavepoint           = `SAVEPOINT audit_relay_row`
	FlowRelayReleaseSavepoint    = `RELEASE SAVEPOINT audit_relay_row`
	FlowRelayRollbackToSavepoint = `ROLLBACK TO SAVEPOINT audit_relay_row`

	FlowMarkAuditOutboxPublished = `UPDATE platform_audit_trail.audit_outbox
	SET published_at = NOW()
	WHERE tenant_id = $1 AND id = $2 AND published_at IS NULL`

	FlowInsertAuditEvent = `INSERT INTO platform_audit_trail.audit_events
	(id, tenant_id, event_type, source, subject, correlation_id, causation_id, tier,
	 actor_subject_id, action_verb, target_type, target_id, outcome_status,
	 payload, headers, occurred_at, occurred_at_ns, chain_seq, prev_hash, event_hash, chain_nonce)
	VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), $8, $9, $10, $11, $12, $13, $14::jsonb, $15::jsonb, $16, $17, $18, $19, $20, $21)
	ON CONFLICT (tenant_id, id) DO NOTHING`

	FlowLockAuditChain = `SELECT pg_advisory_xact_lock(hashtextextended('platform_audit_trail.chain:' || $1, 0))`

	FlowSelectAuditChainHead = `SELECT chain_seq, event_hash FROM platform_audit_trail.audit_events
	WHERE tenant_id = $1 AND chain_seq IS NOT NULL ORDER BY chain_seq DESC LIMIT 1`

	FlowListAuditEventsByTenant = `SELECT id, tenant_id, event_type, tier, payload::text, headers::text, occurred_at_ns
	FROM platform_audit_trail.audit_events
	WHERE tenant_id = $1
	AND ($2 = '' OR (occurred_at, id) > (SELECT occurred_at, id FROM platform_audit_trail.audit_events WHERE tenant_id = $1 AND id = $2))
	ORDER BY occurred_at, id
	LIMIT $3`

	FlowAuditEventExists = `SELECT 1 FROM platform_audit_trail.audit_events WHERE tenant_id = $1 AND id = $2`

	FlowPruneAuditOutbox = `SELECT platform_audit_trail.audit_outbox_prune($1::interval)`

	FlowInsertProcessedEvent = `INSERT INTO platform_audit_trail.processed_events (tenant_id, event_id, event_type)
	VALUES ($1, $2, $3)
	ON CONFLICT (tenant_id, event_id) DO NOTHING`

	FlowPruneProcessedEvents = `SELECT platform_audit_trail.processed_events_prune($1::interval)`
)
