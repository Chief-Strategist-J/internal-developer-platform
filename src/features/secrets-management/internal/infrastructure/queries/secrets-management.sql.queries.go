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
	ORDER BY path
	LIMIT $3`

	FlowInsertVersion = `INSERT INTO secrets_management.secret_versions
	(id, tenant_id, secret_id, version, state, algorithm, key_uri, encrypted_dek, nonce, ciphertext, created_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`

	FlowListVersions = `SELECT id, tenant_id, secret_id, version, state, algorithm, key_uri, encrypted_dek, nonce, ciphertext, created_at, revoked_at
	FROM secrets_management.secret_versions
	WHERE tenant_id = $1 AND secret_id = $2
	ORDER BY version`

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
)
