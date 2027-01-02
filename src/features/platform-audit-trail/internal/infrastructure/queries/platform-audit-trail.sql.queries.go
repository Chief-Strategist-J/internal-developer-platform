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

	flowListSelect = `SELECT id, tenant_id, event_type, tier, payload::text, headers::text, occurred_at_ns
	FROM platform_audit_trail.audit_events
	WHERE tenant_id = $1
	AND ($4 = '' OR payload->>'category' = $4)
	AND (NOT $5::boolean OR payload->>'sensitive' = 'true')
	AND (NOT $6::boolean OR payload->>'sensitive' IS DISTINCT FROM 'true')
	AND ($2 = '' OR (occurred_at, id) `

	flowListAnchor = ` (SELECT occurred_at, id FROM platform_audit_trail.audit_events WHERE tenant_id = $1 AND id = $2))`

	FlowListAuditEventsAsc  = flowListSelect + `>` + flowListAnchor + ` ORDER BY occurred_at, id LIMIT $3`
	FlowListAuditEventsDesc = flowListSelect + `<` + flowListAnchor + ` ORDER BY occurred_at DESC, id DESC LIMIT $3`

	FlowSummarizeAuditEvents = `SELECT COALESCE(payload->>'category', ''), COUNT(*), COUNT(*) FILTER (WHERE payload->>'sensitive' = 'true')
	FROM platform_audit_trail.audit_events
	WHERE tenant_id = $1 AND (NOT $2::boolean OR payload->>'sensitive' IS DISTINCT FROM 'true')
	GROUP BY 1 ORDER BY 1`

	FlowSelectRetention = `SELECT retention_days, version FROM platform_audit_trail.retention_settings WHERE tenant_id = $1`

	FlowInsertRetention = `INSERT INTO platform_audit_trail.retention_settings (tenant_id, retention_days)
	VALUES ($1, $2) ON CONFLICT (tenant_id) DO NOTHING`

	FlowUpdateRetention = `UPDATE platform_audit_trail.retention_settings
	SET retention_days = $2, version = version + 1, updated_at = NOW()
	WHERE tenant_id = $1 AND version = $3`

	FlowAuditEventExists = `SELECT 1 FROM platform_audit_trail.audit_events WHERE tenant_id = $1 AND id = $2`

	FlowPruneAuditOutbox = `SELECT platform_audit_trail.audit_outbox_prune($1::interval)`

	FlowInsertProcessedEvent = `INSERT INTO platform_audit_trail.processed_events (tenant_id, event_id, event_type)
	VALUES ($1, $2, $3)
	ON CONFLICT (tenant_id, event_id) DO NOTHING`

	FlowPruneProcessedEvents = `SELECT platform_audit_trail.processed_events_prune($1::interval)`

	FLOW_CHECK_AUDIT_EVENTS_CHAIN_CONTINUITY = `SELECT cur.tenant_id, cur.id, cur.chain_seq, cur.prev_hash, cur.event_hash
	FROM platform_audit_trail.audit_events cur
	LEFT JOIN platform_audit_trail.audit_events prev
	  ON prev.tenant_id = cur.tenant_id AND prev.chain_seq = cur.chain_seq - 1
	WHERE cur.chain_seq IS NOT NULL
	  AND (
	    (cur.chain_seq = 1 AND cur.prev_hash IS DISTINCT FROM decode(repeat('00', 32), 'hex'))
	    OR (cur.chain_seq > 1 AND (prev.id IS NULL OR cur.prev_hash IS DISTINCT FROM prev.event_hash))
	  )`

	FLOW_CHECK_AUDIT_CHAIN_ROOTS_COVERAGE = `SELECT r.tenant_id, r.id, r.from_seq, r.to_seq, r.leaf_count
	FROM platform_audit_trail.audit_chain_roots r
	WHERE r.leaf_count <> (r.to_seq - r.from_seq + 1)
	   OR EXISTS (
	       SELECT 1
	       FROM generate_series(r.from_seq, r.to_seq) AS gs(seq)
	       LEFT JOIN platform_audit_trail.audit_events e
	         ON e.tenant_id = r.tenant_id AND e.chain_seq = gs.seq
	       WHERE e.id IS NULL
	   )`

	FLOW_CHECK_AUDIT_OUTBOX_PUBLISHED_MISSING_EVENT = `SELECT o.tenant_id, o.id, o.event_type, o.occurred_at, o.published_at
	FROM platform_audit_trail.audit_outbox o
	LEFT JOIN platform_audit_trail.audit_events e
	  ON e.tenant_id = o.tenant_id AND e.id = o.id
	WHERE o.published_at IS NOT NULL AND e.id IS NULL`

	FLOW_CHECK_AUDIT_OUTBOX_STATE_DATA_DISAGREEMENT = `SELECT tenant_id, id, event_type, occurred_at, published_at, relay_attempts
	FROM platform_audit_trail.audit_outbox
	WHERE published_at IS NOT NULL AND published_at < occurred_at`
)
