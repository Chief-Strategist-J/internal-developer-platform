/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY SQL QUERIES (V.3 role 10)

 1. Role:
    - Parameterized PostgreSQL queries for identity_integration schema tables and outbox.
 2. Invariants:
    - Optimistic version updates on mutable entities; zero inline comments below header.
*/
package queries

const (
	SetTenantContext = `SELECT set_config('app.current_tenant_id', $1, true)`

	EnsureTenantRef = `
		INSERT INTO identity_integration.tenant_ref (tenant_id, status)
		VALUES ($1, 'ACTIVE')
		ON CONFLICT (tenant_id) DO NOTHING`

	UpsertIssuer = `
		INSERT INTO identity_integration.identity_issuers (
			tenant_id, id, public_id, issuer_url, client_id, allowed_algs, mfa_required_prod, external_party, jwks_uri
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (tenant_id, issuer_url)
		DO UPDATE SET client_id = EXCLUDED.client_id, allowed_algs = EXCLUDED.allowed_algs, jwks_uri = EXCLUDED.jwks_uri,
		              mfa_required_prod = EXCLUDED.mfa_required_prod, version = identity_issuers.version + 1, updated_at = NOW()`

	SelectIssuerByURL = `
		SELECT tenant_id, id, public_id, issuer_url, client_id, allowed_algs, mfa_required_prod, external_party, jwks_uri, version
		FROM identity_integration.identity_issuers
		WHERE tenant_id = $1 AND issuer_url = $2`

	ListIssuers = `
		SELECT tenant_id, id, public_id, issuer_url, client_id, allowed_algs, mfa_required_prod, external_party, jwks_uri, version
		FROM identity_integration.identity_issuers
		WHERE tenant_id = $1 AND ($2 = '' OR id > $2)
		ORDER BY id ASC
		LIMIT $3`

	SelectUserBySubject = `
		SELECT tenant_id, id, public_id, issuer, subject, email, display_name, status, groups_csv, roles_csv, approved_by, idempotency_key, version
		FROM identity_integration.identity_users
		WHERE tenant_id = $1 AND issuer = $2 AND subject = $3`

	SelectUserByID = `
		SELECT tenant_id, id, public_id, issuer, subject, email, display_name, status, groups_csv, roles_csv, approved_by, idempotency_key, version
		FROM identity_integration.identity_users
		WHERE tenant_id = $1 AND id = $2`

	ListActiveUsersBySubject = `
		SELECT tenant_id, id, public_id, issuer, subject, email, display_name, status, groups_csv, roles_csv, approved_by, idempotency_key, version
		FROM identity_integration.identity_users
		WHERE tenant_id = $1 AND status = 'ACTIVE' AND subject = ANY($2)`

	ListActiveUsers = `
		SELECT tenant_id, id, public_id, issuer, subject, email, display_name, status, groups_csv, roles_csv, approved_by, idempotency_key, version
		FROM identity_integration.identity_users
		WHERE tenant_id = $1 AND status = 'ACTIVE' AND ($2 = '' OR id > $2)
		ORDER BY id ASC
		LIMIT $3`

	ListUsers = `
		SELECT tenant_id, id, public_id, issuer, subject, email, display_name, status, groups_csv, roles_csv, approved_by, idempotency_key, version
		FROM identity_integration.identity_users
		WHERE tenant_id = $1 AND ($2 = '' OR id > $2)
		ORDER BY id ASC
		LIMIT $3`

	InsertUser = `
		INSERT INTO identity_integration.identity_users (
			tenant_id, id, public_id, issuer, subject, email, display_name, status, groups_csv, roles_csv, approved_by, idempotency_key
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`

	UpdateUserOptimistic = `
		UPDATE identity_integration.identity_users
		SET email = $3, display_name = $4, status = $5, groups_csv = $6, roles_csv = $7, approved_by = $8,
		    version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND version = $9`

	InsertSession = `
		INSERT INTO identity_integration.identity_sessions (
			tenant_id, id, public_id, user_id, issuer, subject, acr, amr, groups_snapshot, stepup_at, expires_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (tenant_id, id) DO UPDATE
		SET amr = EXCLUDED.amr,
		    stepup_at = EXCLUDED.stepup_at,
		    expires_at = EXCLUDED.expires_at,
		    version = identity_sessions.version + 1,
		    updated_at = NOW()`

	SelectSession = `
		SELECT tenant_id, id, public_id, user_id, issuer, subject, acr, amr, groups_snapshot, stepup_at, revoked_at, revoke_reason, expires_at, version
		FROM identity_integration.identity_sessions
		WHERE tenant_id = $1 AND id = $2`

	ListUserSessions = `
		SELECT tenant_id, id, public_id, user_id, issuer, subject, acr, amr, groups_snapshot, stepup_at, revoked_at, revoke_reason, expires_at, version
		FROM identity_integration.identity_sessions
		WHERE tenant_id = $1 AND ($2 = '' OR user_id = $2) AND ($3 = '' OR id > $3)
		ORDER BY id ASC
		LIMIT $4`

	RevokeSession = `
		UPDATE identity_integration.identity_sessions
		SET revoked_at = $3, revoke_reason = $4, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND revoked_at IS NULL`

	RevokeSubjectSessions = `
		UPDATE identity_integration.identity_sessions
		SET revoked_at = $4, revoke_reason = $5, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND issuer = $2 AND subject = $3 AND (revoked_at IS NULL OR expires_at > $4)
		RETURNING id`

	InsertGroupMapping = `
		INSERT INTO identity_integration.identity_group_mappings (
			tenant_id, id, public_id, group_id, role_name, scope, status, approved_by, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`

	UpdateGroupMappingOptimistic = `
		UPDATE identity_integration.identity_group_mappings
		SET status = $3, approved_by = $4, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND version = $5`

	SelectGroupMapping = `
		SELECT tenant_id, id, public_id, group_id, role_name, scope, status, approved_by, created_by, version
		FROM identity_integration.identity_group_mappings
		WHERE tenant_id = $1 AND id = $2`

	ListGroupMappings = `
		SELECT tenant_id, id, public_id, group_id, role_name, scope, status, approved_by, created_by, version
		FROM identity_integration.identity_group_mappings
		WHERE tenant_id = $1 AND ($2 = '' OR id > $2)
		ORDER BY id ASC
		LIMIT $3`

	ListCITrusts = `
		SELECT tenant_id, id, public_id, service_name, environment, repository_id, resolved_repo_id,
		       owner_id_condition, protected_refs, status, approved_by, terraform_stack_hcl, pr_ref, version
		FROM identity_integration.identity_ci_trusts
		WHERE tenant_id = $1 AND ($2 = '' OR id > $2)
		ORDER BY id ASC
		LIMIT $3`

	InsertCITrust = `
		INSERT INTO identity_integration.identity_ci_trusts (
			tenant_id, id, public_id, service_name, environment, repository_id, resolved_repo_id,
			owner_id_condition, protected_refs, status, approved_by, terraform_stack_hcl, pr_ref
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`

	UpdateCITrustOptimistic = `
		UPDATE identity_integration.identity_ci_trusts
		SET status = $3, approved_by = $4, terraform_stack_hcl = $5, pr_ref = $6, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND version = $7`

	SelectCITrust = `
		SELECT tenant_id, id, public_id, service_name, environment, repository_id, resolved_repo_id,
		       owner_id_condition, protected_refs, status, approved_by, terraform_stack_hcl, pr_ref, version
		FROM identity_integration.identity_ci_trusts
		WHERE tenant_id = $1 AND id = $2`

	FindApprovedCITrust = `
		SELECT tenant_id, id, public_id, service_name, environment, repository_id, resolved_repo_id,
		       owner_id_condition, protected_refs, status, approved_by, terraform_stack_hcl, pr_ref, version
		FROM identity_integration.identity_ci_trusts
		WHERE tenant_id = $1 AND service_name = $2 AND environment = $3 AND repository_id = $4 AND status = 'APPROVED'
		LIMIT 1`

	UpsertWorkloadIdentity = `
		INSERT INTO identity_integration.identity_workload_identities (
			tenant_id, id, public_id, app_name, env_uid, k8s_sa, gcp_sa, spiffe_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (tenant_id, app_name, env_uid)
		DO UPDATE SET k8s_sa = EXCLUDED.k8s_sa, gcp_sa = EXCLUDED.gcp_sa, spiffe_id = EXCLUDED.spiffe_id,
		              version = identity_workload_identities.version + 1, updated_at = NOW()`

	SelectWorkloadIdentity = `
		SELECT tenant_id, id, public_id, app_name, env_uid, k8s_sa, gcp_sa, spiffe_id, version
		FROM identity_integration.identity_workload_identities
		WHERE tenant_id = $1 AND app_name = $2 AND env_uid = $3`

	InsertAuditEvent = `
		INSERT INTO identity_integration.identity_audit_events (
			tenant_id, id, public_id, actor_id, event_type, target_ref, detail
		) VALUES ($1, $2, $3, $4, $5, $6, $7)`

	ListAuditEvents = `
		SELECT tenant_id, id, public_id, actor_id, event_type, target_ref, detail, created_at
		FROM identity_integration.identity_audit_events
		WHERE tenant_id = $1 AND ($2 = '' OR id > $2)
		ORDER BY id ASC
		LIMIT $3`

	InsertOutboxEvent = `
		INSERT INTO identity_integration.identity_outbox (tenant_id, id, topic, payload)
		VALUES ($1, $2, $3, json_build_object('userId', $4::text, 'traceparent', $5::text)::text)`

	RelayReadScope   = `SET LOCAL ROLE svc_platform_worker; SELECT set_config('app.statement_scope', 'platform', true)`
	RelayResetScope  = `RESET ROLE; SELECT set_config('app.statement_scope', '', true)`
	RelaySelect      = `SELECT id, tenant_id, topic, id, (payload::jsonb - 'traceparent')::text, created_at, json_build_object('traceparent', payload::jsonb->>'traceparent')::text FROM identity_integration.identity_outbox WHERE published = FALSE AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, created_at, id LIMIT $1`
	RelayTenantScope = `SELECT set_config('role', 'svc_identity_integration', true), set_config('app.current_tenant_id', $1, true)`
	RelayMark        = `UPDATE identity_integration.identity_outbox SET published = TRUE WHERE tenant_id = $1 AND id = $2`

	RelayFail = `UPDATE identity_integration.identity_outbox SET attempts = attempts + 1 WHERE tenant_id = $1 AND id = $2 RETURNING attempts`

	UpsertRevocationMarker = `
		INSERT INTO identity_integration.identity_revocation_markers (
			tenant_id, marker_key, issuer, subject, session_id, reason, issued_at, expires_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (tenant_id, marker_key)
		DO UPDATE SET issued_at = GREATEST(identity_revocation_markers.issued_at, EXCLUDED.issued_at),
		              expires_at = EXCLUDED.expires_at, reason = EXCLUDED.reason`

	SelectRevocationMarker = `
		SELECT tenant_id, marker_key, issuer, subject, session_id, reason, issued_at, expires_at
		FROM identity_integration.identity_revocation_markers
		WHERE tenant_id = $1 AND marker_key = $2 AND expires_at > NOW()`

	UpsertOIDCState = `
		INSERT INTO identity_integration.identity_oidc_states (
			tenant_id, state_token, issuer_url, nonce, redirect_uri, consumed, expires_at
		) VALUES ($1, $2, $3, $4, $5, FALSE, $6)
		ON CONFLICT (tenant_id, state_token)
		DO UPDATE SET nonce = EXCLUDED.nonce, redirect_uri = EXCLUDED.redirect_uri, consumed = FALSE, expires_at = EXCLUDED.expires_at`

	ConsumeOIDCState = `
		UPDATE identity_integration.identity_oidc_states
		SET consumed = TRUE
		WHERE tenant_id = $1 AND state_token = $2 AND consumed = FALSE AND expires_at > $3
		RETURNING tenant_id, state_token, issuer_url, nonce, redirect_uri, consumed, expires_at`

	FlowCheckIdentityIntegrity = `
		SELECT s.id FROM identity_integration.identity_sessions s
		JOIN identity_integration.identity_users u ON u.tenant_id = s.tenant_id AND u.id = s.user_id
		WHERE u.status = 'SUSPENDED' AND s.revoked_at IS NULL`
)
