/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY INTEGRITY QUERIES (V.3 role 10, DC-12, T-25)

 1. Role:
    - Defines FLOW_CHECK_* SQL integrity queries for invariants a single-row CHECK cannot express.
 2. Invariants:
    - Zero inline comments below this header.
*/
package queries

const (
	SetTenantContext = `SELECT set_config('app.current_tenant', $1, true)`

	UpsertTenantRef = `
		INSERT INTO image_security.tenant_ref (tenant_id)
		VALUES ($1)
		ON CONFLICT (tenant_id) DO NOTHING`

	SelectActiveWaiver = `
		SELECT id, cve_id, approved_by, reason, compensating_controls, expires_at
		FROM image_security.security_waivers
		WHERE tenant_id = $1 AND image_digest = $2 AND cve_id = $3 AND expires_at > NOW()
		LIMIT 1`

	UpsertSecurityWaiver = `
		INSERT INTO image_security.security_waivers (
			id, public_id, tenant_id, image_digest, cve_id, approved_by, reason, compensating_controls, expires_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (tenant_id, image_digest, cve_id)
		DO UPDATE SET approved_by = EXCLUDED.approved_by,
		              reason = EXCLUDED.reason,
		              compensating_controls = EXCLUDED.compensating_controls,
		              expires_at = EXCLUDED.expires_at,
		              version = image_security.security_waivers.version + 1,
		              updated_at = NOW()`

	InsertImageScan = `
		INSERT INTO image_security.image_scans (
			id, public_id, tenant_id, namespace, image_repository, image_digest,
			status, admitted, block_reason, highest_priority,
			prio0_count, prio1_count, prio2_count, prio_u_count,
			secrets_count, has_valid_sbom, waiver_applied
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`

	InsertImageScanTransition = `
		INSERT INTO image_security.image_scan_transitions (
			id, tenant_id, scan_id, from_status, to_status, reason
		) VALUES ($1, $2, $3, $4, $5, $6)`

	SelectLatestScanByDigest = `
		SELECT id, public_id, tenant_id, namespace, image_repository, image_digest,
		       status, admitted, block_reason, highest_priority,
		       prio0_count, prio1_count, prio2_count, prio_u_count,
		       secrets_count, has_valid_sbom, waiver_applied, created_at
		FROM image_security.image_scans
		WHERE tenant_id = $1 AND image_digest = $2
		ORDER BY created_at DESC LIMIT 1`

	UpsertRuntimeDigestInventory = `
		INSERT INTO image_security.runtime_digest_inventory (
			id, tenant_id, cluster_id, namespace, workload_name, slot, image_digest, last_scanned_at, image_repository
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (tenant_id, cluster_id, namespace, workload_name, slot)
		DO UPDATE SET image_digest = EXCLUDED.image_digest,
		              image_repository = COALESCE(NULLIF(EXCLUDED.image_repository, ''), runtime_digest_inventory.image_repository),
		              last_scanned_at = CASE
		                  WHEN EXCLUDED.last_scanned_at = to_timestamp(0) AND runtime_digest_inventory.image_digest = EXCLUDED.image_digest
		                  THEN runtime_digest_inventory.last_scanned_at
		                  ELSE EXCLUDED.last_scanned_at
		              END,
		              updated_at = NOW()`

	ListRuntimeDigestInventory = `
		SELECT id, tenant_id, cluster_id, namespace, workload_name, slot, image_digest, last_scanned_at, image_repository
		FROM image_security.runtime_digest_inventory
		WHERE tenant_id = $1
		ORDER BY updated_at DESC, id`

	PageRuntimeDigestInventory = `
		SELECT id, tenant_id, cluster_id, namespace, workload_name, slot, image_digest, last_scanned_at, image_repository
		FROM image_security.runtime_digest_inventory
		WHERE tenant_id = $1
		AND ($2 = '' OR (updated_at, id) < (SELECT updated_at, id FROM image_security.runtime_digest_inventory WHERE id::text = $2))
		ORDER BY updated_at DESC, id DESC
		LIMIT $3;`

	ListAllRuntimeDigestInventory = `
		SELECT id, tenant_id, cluster_id, namespace, workload_name, slot, image_digest, last_scanned_at, image_repository
		FROM image_security.runtime_digest_inventory
		ORDER BY updated_at DESC, id`

	FindRuntimeDigestInventoryByDigest = `
		SELECT id, tenant_id, cluster_id, namespace, workload_name, slot, image_digest, last_scanned_at, image_repository
		FROM image_security.runtime_digest_inventory
		WHERE tenant_id = $1 AND image_digest = $2
		ORDER BY updated_at DESC`

	FlowCheckImageSecurityScansWithoutTransitions = `
		SELECT s.id
		FROM image_security.image_scans s
		LEFT JOIN image_security.image_scan_transitions t ON t.scan_id = s.id
		WHERE t.id IS NULL`

	FlowCheckImageSecurityStaleRuntimeDigests = `
		SELECT id, tenant_id, namespace, workload_name, slot, image_digest
		FROM image_security.runtime_digest_inventory
		WHERE last_scanned_at < NOW() - ($1::interval)`

	InsertVEXStatement = `
		INSERT INTO image_security.vex_statements (
			id, public_id, tenant_id, image_digest, cve_id, status, justification, approved_by, expires_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`

	ListActiveVEXByDigest = `
		SELECT public_id, cve_id, image_digest, status, justification, approved_by, expires_at
		FROM image_security.vex_statements
		WHERE tenant_id = $1 AND image_digest = $2 AND expires_at > NOW()
		ORDER BY created_at DESC`

	InsertDigestQuarantine = `
		INSERT INTO image_security.digest_quarantines (
			id, public_id, tenant_id, image_digest, reason, playbook_ref, revoked_by, active
		) VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE)`

	IsDigestQuarantined = `
		SELECT reason
		FROM image_security.digest_quarantines
		WHERE tenant_id = $1 AND image_digest = $2 AND active = TRUE
		ORDER BY revoked_at DESC
		LIMIT 1`

	FlowCheckImageSecurityVEXAndQuarantines = `
		SELECT q.id, q.tenant_id, q.image_digest
		FROM image_security.digest_quarantines q
		JOIN image_security.runtime_digest_inventory r
		  ON r.tenant_id = q.tenant_id AND r.image_digest = q.image_digest
		WHERE q.active = TRUE`

	InsertImageSecurityOutbox = `
		INSERT INTO image_security.outbox (
			tenant_id, id, aggregate_type, aggregate_id, event_type, schema_version, payload_json
		) VALUES ($1, $2, $3, $4, $5, 'v1', $6::jsonb)`
)

const (
	RelayReadScope  = `SET LOCAL ROLE svc_platform_worker; SELECT set_config('app.statement_scope', 'platform', true)`
	RelayResetScope = `RESET ROLE; SELECT set_config('app.statement_scope', '', true)`
	RelaySelect     = `SELECT id::text, tenant_id, event_type, aggregate_type || '/' || aggregate_id, payload_json::text, occurred_at, headers::text
	FROM image_security.outbox
	WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, occurred_at, id LIMIT $1`
	RelayTenantScope = `SELECT set_config('role', 'svc_image_security', true), set_config('app.current_tenant_id', $1, true)`
	RelayMark        = `UPDATE image_security.outbox SET published_at = now() WHERE tenant_id = $1 AND id::text = $2`

	RelayFail = `UPDATE image_security.outbox SET attempts = attempts + 1 WHERE tenant_id = $1 AND id::text = $2 RETURNING attempts`
)
