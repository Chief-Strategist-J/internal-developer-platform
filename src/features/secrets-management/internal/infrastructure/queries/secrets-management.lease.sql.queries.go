/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT LEASE SQL (V.3 role 12, D-07)

 1. Role:
    - SQL for database roles and leases, and the statements run on a target database.
 2. Invariants:
    - Identifiers and literals in target statements are quoted by the adapter; values elsewhere are parameters.
    - Zero inline comments below this header.
*/
package queries

const (
	FlowInsertDatabaseRole = `INSERT INTO secrets_management.database_roles
	(id, public_id, tenant_id, name, engine, connection_path, grant_roles, default_ttl_seconds, max_ttl_seconds, created_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`

	FlowSelectDatabaseRole = `SELECT id, public_id, tenant_id, name, engine, connection_path, grant_roles, default_ttl_seconds, max_ttl_seconds, created_at
	FROM secrets_management.database_roles
	WHERE tenant_id = $1 AND name = $2`

	leaseColumns = `id, public_id, tenant_id, role_name, connection_path, username, target, state, reason, request_key, issued_by,
	last_error_code, version, attempts, ttl_seconds, issued_at, expires_at, max_expires_at, due_at, revoked_at`

	FlowInsertLease = `INSERT INTO secrets_management.leases (` + leaseColumns + `)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)`

	FlowSelectLeaseByRequest = `SELECT ` + leaseColumns + `
	FROM secrets_management.leases
	WHERE tenant_id = $1 AND issued_by = $2 AND request_key = $3`

	FlowLockLease = `SELECT ` + leaseColumns + `
	FROM secrets_management.leases
	WHERE tenant_id = $1 AND public_id = $2
	FOR UPDATE`

	FlowUpdateLease = `UPDATE secrets_management.leases
	SET state = $3, reason = $4, last_error_code = $5, version = $6, attempts = $7, expires_at = $8, due_at = $9, revoked_at = $10
	WHERE tenant_id = $1 AND public_id = $2`

	FlowListLeases = `SELECT ` + leaseColumns + `
	FROM secrets_management.leases
	WHERE tenant_id = $1 AND public_id > $2
	ORDER BY public_id
	LIMIT $3`

	FlowLiveLeasesByConnection = `SELECT ` + leaseColumns + `
	FROM secrets_management.leases
	WHERE tenant_id = $1 AND connection_path = $2 AND state <> 'revoked'
	ORDER BY public_id
	FOR UPDATE`

	FlowDueLeases = `SELECT tenant_id, public_id
	FROM secrets_management.leases
	WHERE due_at <= $1
	ORDER BY due_at
	LIMIT $2`

	TargetRoleExists = `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)`

	TargetRolePrivileged = `SELECT EXISTS (SELECT 1 FROM pg_roles r
	WHERE (r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR r.rolbypassrls OR r.rolname LIKE 'pg\_%')
	AND pg_has_role($1::name, r.oid, 'MEMBER'))`

	TargetCreateRole = `CREATE ROLE %s LOGIN PASSWORD %s VALID UNTIL %s IN ROLE %s`

	TargetExtendRole = `ALTER ROLE %s VALID UNTIL %s`

	TargetAdoptRole = `GRANT %s TO CURRENT_USER`

	TargetDisableRole = `ALTER ROLE %s NOLOGIN`

	TargetTerminateSessions = `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename = $1`

	TargetReassignOwned = `REASSIGN OWNED BY %s TO CURRENT_USER`

	TargetDropOwned = `DROP OWNED BY %s`

	TargetDropRole = `DROP ROLE %s`
)

const (
	FlowPruneRetrievals = `DELETE FROM secrets_management.lease_retrievals WHERE tenant_id = $1 AND expires_at <= $2`
	FlowInsertRetrieval = `INSERT INTO secrets_management.lease_retrievals (tenant_id, lease_public_id, token_hash, ciphertext, expires_at)
VALUES ($1, $2, $3, $4, $5)`
	FlowTakeRetrieval = `DELETE FROM secrets_management.lease_retrievals
WHERE tenant_id = $1 AND lease_public_id = $2 AND token_hash = $3 AND expires_at > $4 RETURNING ciphertext`

	FlowUpsertOrphanResolution = `INSERT INTO secrets_management.orphan_lease_resolutions
	(id, tenant_id, lease_id, lease_public_id, username, target, connection_path, role_name, last_error_code, attempts, status, created_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	ON CONFLICT (tenant_id, lease_id) DO NOTHING`

	FlowResolveOrphanResolution = `UPDATE secrets_management.orphan_lease_resolutions
	SET status = 'resolved', resolved_at = $3, resolved_by = $4
	WHERE tenant_id = $1 AND lease_id = $2 AND status = 'open'`
)
