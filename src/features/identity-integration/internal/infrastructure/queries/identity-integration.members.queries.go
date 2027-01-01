/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MEMBER DIRECTORY QUERIES (V.3 role 10)

 1. Role:
    - Parameterized queries for the member list, counts, settings and photos.
 2. Invariants:
    - Tenant scoped; zero inline comments below header.
*/
package queries

const (
	ListDirectory = `
		SELECT u.id, u.subject, u.display_name, u.status = 'ACTIVE', p.user_id IS NOT NULL
		FROM identity_integration.identity_users u
		LEFT JOIN identity_integration.identity_member_photos p ON p.tenant_id = u.tenant_id AND p.user_id = u.id
		WHERE u.tenant_id = $1 AND ($2 = '' OR u.id > $2)
		ORDER BY u.id
		LIMIT $3`

	ListMembers = `
		SELECT u.id, u.subject, u.email, u.display_name, u.status, u.roles_csv, u.version, s.last_active, p.updated_at,
		       (u.id = $2 OR u.issuer || '|' || u.subject = $2)
		FROM identity_integration.identity_users u
		LEFT JOIN (SELECT user_id, MAX(updated_at) AS last_active FROM identity_integration.identity_sessions
		           WHERE tenant_id = $1 GROUP BY user_id) s ON s.user_id = u.id
		LEFT JOIN identity_integration.identity_member_photos p ON p.tenant_id = u.tenant_id AND p.user_id = u.id
		WHERE u.tenant_id = $1 AND ($3 = '' OR u.id > $3) AND ($4 = '' OR u.status = $4)
		  AND ($5 = '' OR $5 = ANY(string_to_array(u.roles_csv, ',')))
		  AND ($6 = '' OR position(lower($6) IN lower(u.display_name || ' ' || u.email)) > 0)
		ORDER BY u.id ASC
		LIMIT $7`

	CountMembersByStatus = `
		SELECT status, COUNT(*) FROM identity_integration.identity_users WHERE tenant_id = $1 GROUP BY status`

	CountMembersByRole = `
		SELECT r.role, COUNT(*)
		FROM identity_integration.identity_users u, unnest(string_to_array(u.roles_csv, ',')) AS r(role)
		WHERE u.tenant_id = $1 AND r.role <> ''
		GROUP BY r.role ORDER BY r.role`

	SelectMemberID = `
		SELECT id FROM identity_integration.identity_users
		WHERE tenant_id = $1 AND (id = $2 OR issuer || '|' || subject = $2)`

	SelectMemberSettings = `
		SELECT seat_limit, max_photo_bytes, version FROM identity_integration.identity_member_settings WHERE tenant_id = $1`

	InsertMemberSettings = `
		INSERT INTO identity_integration.identity_member_settings (tenant_id, seat_limit, max_photo_bytes, created_by)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (tenant_id) DO NOTHING
		RETURNING version`

	UpdateMemberSettings = `
		UPDATE identity_integration.identity_member_settings
		SET seat_limit = $2, max_photo_bytes = $3, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND version = $4
		RETURNING version`

	UpsertMemberPhoto = `
		INSERT INTO identity_integration.identity_member_photos (tenant_id, user_id, content_type, data)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (tenant_id, user_id)
		DO UPDATE SET content_type = EXCLUDED.content_type, data = EXCLUDED.data, updated_at = NOW()`

	SelectMemberPhoto = `
		SELECT content_type, data FROM identity_integration.identity_member_photos WHERE tenant_id = $1 AND user_id = $2`

	DeleteMemberPhoto = `
		DELETE FROM identity_integration.identity_member_photos WHERE tenant_id = $1 AND user_id = $2`
)
