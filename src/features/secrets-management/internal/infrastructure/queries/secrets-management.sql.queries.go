/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT SQL QUERIES (V.3 role 12, D-07)

 1. Role:
    - The only place SQL text lives. All tables are schema-qualified.
 2. Invariants:
    - No SELECT *; envelope columns are written once and never updated. Every tenant query filters by tenant_id on top of RLS.
    - Zero inline comments below this header.
*/
package queries

const (
	FlowInsertTenantKey = `INSERT INTO secrets_management.tenant_keys
	(id, tenant_id, key_uri, state, created_at)
	VALUES ($1, $2, $3, $4, $5)`

	FlowSelectActiveTenantKey = `SELECT id, tenant_id, key_uri, state, created_at
	FROM secrets_management.tenant_keys
	WHERE tenant_id = $1 AND state = 'active'`

	FlowInsertSecret = `INSERT INTO secrets_management.secrets
	(id, public_id, tenant_id, path, secret_type, state, current_version, created_at, updated_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`

	FlowSelectSecret = `SELECT id, public_id, tenant_id, path, secret_type, state, current_version, created_at, updated_at, revoked_at
	FROM secrets_management.secrets
	WHERE tenant_id = $1 AND path = $2`

	FlowSelectSecretByPublicID = `SELECT id, public_id, tenant_id, path, secret_type, state, current_version, created_at, updated_at, revoked_at
	FROM secrets_management.secrets
	WHERE tenant_id = $1 AND public_id = $2`

	FlowLockSecret = FlowSelectSecret + ` FOR UPDATE`

	FlowUpdateSecret = `UPDATE secrets_management.secrets
	SET state = $3, current_version = $4, updated_at = $5, revoked_at = $6
	WHERE tenant_id = $1 AND id = $2`

	FlowListSecrets = `SELECT id, public_id, tenant_id, path, secret_type, state, current_version, created_at, updated_at, revoked_at
	FROM secrets_management.secrets
	WHERE tenant_id = $1 AND path > $2
	ORDER BY path, id
	LIMIT $3`

	FlowInsertVersion = `INSERT INTO secrets_management.secret_versions
	(id, tenant_id, secret_id, version, state, algorithm, key_uri, encrypted_dek, nonce, ciphertext, created_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`

	FlowListVersions = `SELECT id, tenant_id, secret_id, version, state, algorithm, key_uri, encrypted_dek, nonce, ciphertext, created_at, revoked_at
	FROM secrets_management.secret_versions
	WHERE tenant_id = $1 AND secret_id = $2
	ORDER BY version, id`

	FlowUpdateVersionState = `UPDATE secrets_management.secret_versions
	SET state = $3, revoked_at = $4
	WHERE tenant_id = $1 AND id = $2`

	FlowInsertBinding = `INSERT INTO secrets_management.secret_bindings
	(id, tenant_id, secret_id, subject_kind, subject_ref, created_at)
	VALUES ($1, $2, $3, $4, $5, $6)`

	FlowHasBinding = `SELECT EXISTS (SELECT 1
	FROM secrets_management.secret_bindings
	WHERE tenant_id = $1 AND secret_id = $2 AND subject_kind = $3 AND subject_ref = $4)`

	FlowInsertOutbox = `INSERT INTO secrets_management.secrets_outbox
	(id, tenant_id, aggregate_type, aggregate_id, event_type, schema_version, visibility, payload, headers, occurred_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9::jsonb, $10)`

	FlowClaimPendingOutbox = `SELECT id, tenant_id, aggregate_type, aggregate_id, event_type, payload::text, headers::text, occurred_at
	FROM secrets_management.secrets_outbox
	WHERE published_at IS NULL
	ORDER BY occurred_at, id
	LIMIT $1
	FOR UPDATE SKIP LOCKED`

	FlowMarkOutboxPublished = `UPDATE secrets_management.secrets_outbox
	SET published_at = NOW()
	WHERE tenant_id = $1 AND id = $2 AND published_at IS NULL`

	FlowPruneOutbox = `SELECT secrets_management.secrets_outbox_prune($1::interval)`

	FLOW_CHECK_SECRETS_CURRENT_VERSION_DRIFT = `SELECT s.tenant_id, s.id, s.public_id, s.state, s.current_version
	FROM secrets_management.secrets s
	LEFT JOIN secrets_management.secret_versions v
	  ON v.tenant_id = s.tenant_id AND v.secret_id = s.id AND v.version = s.current_version
	WHERE v.id IS NULL
	   OR (s.state = 'active' AND v.state <> 'active')
	   OR (s.state = 'revoked' AND EXISTS (
	       SELECT 1 FROM secrets_management.secret_versions av
	       WHERE av.tenant_id = s.tenant_id AND av.secret_id = s.id AND av.state <> 'revoked'))`

	FLOW_CHECK_LEASES_CONNECTION_PATH_DRIFT = `SELECT l.tenant_id, l.id, l.public_id, l.role_name, l.connection_path, r.connection_path
	FROM secrets_management.leases l
	JOIN secrets_management.database_roles r
	  ON r.tenant_id = l.tenant_id AND r.name = l.role_name
	WHERE l.connection_path <> r.connection_path`

	FLOW_CHECK_LEASES_STATE_DATA_DISAGREEMENT = `SELECT tenant_id, id, public_id, state, reason, last_error_code, expires_at, due_at
	FROM secrets_management.leases
	WHERE (state = 'active' AND (due_at IS NULL OR due_at > expires_at))
	   OR (state = 'revoking' AND (due_at IS NULL OR reason = ''))
	   OR (state = 'orphaned' AND last_error_code = '')`

	FLOW_CHECK_TENANT_KEYS_MISSING_ACTIVE = `SELECT s.tenant_id, s.id, s.public_id, s.path
	FROM secrets_management.secrets s
	LEFT JOIN secrets_management.tenant_keys k
	  ON k.tenant_id = s.tenant_id AND k.state = 'active'
	WHERE s.state = 'active' AND k.id IS NULL`

	FLOW_CHECK_LEASE_RETRIEVALS_TENANT_MISMATCH = `SELECT lr.tenant_id, lr.lease_public_id, l.tenant_id
	FROM secrets_management.lease_retrievals lr
	JOIN secrets_management.leases l
	  ON l.public_id = lr.lease_public_id
	WHERE lr.tenant_id <> l.tenant_id`
)
