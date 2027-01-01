/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORGANISATION QUERIES (V.3 role 10)

 1. Role:
    - Parameterized queries for the admin connection, invites and directory profiles.
 2. Invariants:
    - Tenant scoped; an invite is pending only until its account appears as a member; zero inline comments below header.
*/
package queries

const (
	SelectAdminConnection = `
		SELECT base_url, realm, client_id, secret_ref, invite_lifetime_hours, version
		FROM identity_integration.identity_idp_admin WHERE tenant_id = $1`

	InsertAdminConnection = `
		INSERT INTO identity_integration.identity_idp_admin (tenant_id, base_url, realm, client_id, secret_ref, invite_lifetime_hours, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (tenant_id) DO NOTHING
		RETURNING version`

	UpdateAdminConnection = `
		UPDATE identity_integration.identity_idp_admin
		SET base_url = $2, realm = $3, client_id = $4, secret_ref = $5, invite_lifetime_hours = $6, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND version = $7
		RETURNING version`

	pendingInvite = `
		NOT EXISTS (SELECT 1 FROM identity_integration.identity_users m WHERE m.tenant_id = i.tenant_id AND m.subject = i.idp_user_id)`

	selectInvite = `
		SELECT i.id, i.email, i.role_name, i.idp_user_id, i.created_by, COALESCE(NULLIF(u.display_name, ''), u.email, i.created_by), i.created_at, i.sent_at, i.version
		FROM identity_integration.identity_invites i
		LEFT JOIN identity_integration.identity_users u ON u.tenant_id = i.tenant_id AND (u.id = i.created_by OR u.issuer || '|' || u.subject = i.created_by)
		WHERE i.tenant_id = $1 AND ` + pendingInvite

	ListInvites = selectInvite + ` AND ($2 = '' OR i.id > $2) ORDER BY i.id LIMIT $3`

	SelectInvite = selectInvite + ` AND i.id = $2`

	CountInvites = `
		SELECT COUNT(*) FROM identity_integration.identity_invites i WHERE i.tenant_id = $1 AND ` + pendingInvite

	SelectEmailUse = `
		SELECT EXISTS (SELECT 1 FROM identity_integration.identity_users WHERE tenant_id = $1 AND lower(email) = $2),
		       EXISTS (SELECT 1 FROM identity_integration.identity_invites i WHERE i.tenant_id = $1 AND i.email = $2 AND ` + pendingInvite + `)`

	UpsertInvite = `
		INSERT INTO identity_integration.identity_invites (tenant_id, id, email, role_name, idp_user_id, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (tenant_id, email)
		DO UPDATE SET id = EXCLUDED.id, role_name = EXCLUDED.role_name, idp_user_id = EXCLUDED.idp_user_id,
		              created_by = EXCLUDED.created_by, created_at = NOW(), sent_at = NOW(), version = 1`

	UpdateInvite = `
		UPDATE identity_integration.identity_invites
		SET role_name = $3, sent_at = $4, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND version = $5`

	DeleteInvite = `
		DELETE FROM identity_integration.identity_invites WHERE tenant_id = $1 AND id = $2`

	ListOrg = `
		SELECT u.id, u.email, u.display_name, u.roles_csv, ph.updated_at, (u.id = $2 OR u.issuer || '|' || u.subject = $2),
		       COALESCE(p.title, ''), COALESCE(p.team, ''), COALESCE(p.manager_id, ''), COALESCE(p.location, ''),
		       COALESCE(p.timezone, ''), COALESCE(to_char(p.joined_on, 'YYYY-MM-DD'), ''), COALESCE(p.version, 0)
		FROM identity_integration.identity_users u
		LEFT JOIN identity_integration.identity_member_profiles p ON p.tenant_id = u.tenant_id AND p.user_id = u.id
		LEFT JOIN identity_integration.identity_member_photos ph ON ph.tenant_id = u.tenant_id AND ph.user_id = u.id
		WHERE u.tenant_id = $1 AND u.status = 'ACTIVE' AND ($3 = '' OR u.id > $3)
		ORDER BY u.id
		LIMIT $4`

	SelectManagerID = `
		SELECT COALESCE(manager_id, '') FROM identity_integration.identity_member_profiles WHERE tenant_id = $1 AND user_id = $2`

	InsertProfile = `
		INSERT INTO identity_integration.identity_member_profiles (tenant_id, user_id, title, team, manager_id, location, timezone, joined_on, created_by)
		VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, '')::date, $9)
		ON CONFLICT (tenant_id, user_id) DO NOTHING
		RETURNING version`

	UpdateProfile = `
		UPDATE identity_integration.identity_member_profiles
		SET title = NULLIF($3, ''), team = NULLIF($4, ''), manager_id = NULLIF($5, ''), location = NULLIF($6, ''),
		    timezone = NULLIF($7, ''), joined_on = NULLIF($8, '')::date, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND user_id = $2 AND version = $9
		RETURNING version`
)
