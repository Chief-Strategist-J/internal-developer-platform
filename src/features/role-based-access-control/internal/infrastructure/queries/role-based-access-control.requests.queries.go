package queries

const (
	accessRequestColumns = `id, requester_id, current_roles, role_name, target, reason, duration_seconds,
		CASE WHEN status = 'PENDING' AND expires_at <= NOW() THEN 'EXPIRED' ELSE status END,
		COALESCE(decided_by, ''), decided_at, decision_reason, expires_at, version, created_at`

	FlowGetAccessRequest = `
		SELECT ` + accessRequestColumns + `
		FROM role_based_access_control.access_requests
		WHERE tenant_id = $1 AND id = $2;
	`

	FlowListAccessRequests = `
		SELECT ` + accessRequestColumns + `
		FROM role_based_access_control.access_requests
		WHERE tenant_id = $1 AND ($2 = '' OR requester_id = $2) AND ($3 = '' OR status = $3)
		  AND (status <> 'PENDING' OR expires_at IS NULL OR expires_at > NOW())
		  AND ($4 = '' OR (created_at, id) < (SELECT c.created_at, c.id FROM role_based_access_control.access_requests c WHERE c.tenant_id = $1 AND c.id = $4))
		ORDER BY created_at DESC, id DESC
		LIMIT $5;
	`

	FlowCountAccessRequests = `
		SELECT status, COUNT(*)
		FROM role_based_access_control.access_requests
		WHERE tenant_id = $1 AND ($2 = '' OR requester_id = $2)
		  AND (status <> 'PENDING' OR expires_at IS NULL OR expires_at > NOW())
		GROUP BY status;
	`

	FlowExpireAccessRequests = `
		UPDATE role_based_access_control.access_requests
		SET status = 'EXPIRED', version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND status = 'PENDING' AND expires_at <= NOW();
	`

	FlowInsertAccessRequest = `
		INSERT INTO role_based_access_control.access_requests
			(id, tenant_id, requester_id, current_roles, role_name, target, reason, duration_seconds, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);
	`

	FlowDecideAccessRequest = `
		UPDATE role_based_access_control.access_requests
		SET status = $3, decided_by = $4, decided_at = NOW(), decision_reason = $5, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND version = $6 AND status = 'PENDING' AND (expires_at IS NULL OR expires_at > NOW());
	`

	FlowGetAccessSettings = `
		SELECT request_expiry_days, guest_max_lifetime_days, ending_soon_days, undo_window_minutes, version
		FROM role_based_access_control.access_settings
		WHERE tenant_id = $1;
	`

	FlowSaveAccessSettings = `
		INSERT INTO role_based_access_control.access_settings AS s
			(tenant_id, request_expiry_days, guest_max_lifetime_days, ending_soon_days, undo_window_minutes, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (tenant_id) DO UPDATE
		SET request_expiry_days = $2, guest_max_lifetime_days = $3, ending_soon_days = $4, undo_window_minutes = $5,
			updated_by = $6, version = s.version + 1, updated_at = NOW()
		WHERE s.version = $7;
	`

	FlowListGuestGrants = `
		SELECT id, subject_id, target_namespace, role, status, expires_at, COALESCE(revoked_by, ''), created_at, updated_at, version
		FROM role_based_access_control.access_grants
		WHERE tenant_id = $1 AND expires_at > NOW() AND status IN ('ACTIVE', 'REVOKED') AND role <> $2 AND ($3 = '' OR id > $3)
		ORDER BY id
		LIMIT $4;
	`

	FlowExtendGrant = `
		UPDATE role_based_access_control.access_grants
		SET expires_at = $3, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND status = 'ACTIVE' AND version = $4;
	`

	FlowInsertGrantExtension = `
		INSERT INTO role_based_access_control.access_grant_extensions
			(batch_id, grant_id, tenant_id, previous_expires_at, new_expires_at, created_by, undo_until)
		VALUES ($1, $2, $3, $4, $5, $6, $7);
	`

	FlowUndoGrantExtensions = `
		WITH restored AS (
			UPDATE role_based_access_control.access_grants g
			SET expires_at = e.previous_expires_at, version = g.version + 1, updated_at = NOW()
			FROM role_based_access_control.access_grant_extensions e
			WHERE e.tenant_id = $1 AND e.batch_id = $2 AND e.undone_at IS NULL AND e.undo_until > NOW()
			  AND g.tenant_id = $1 AND g.id = e.grant_id AND g.status = 'ACTIVE' AND g.expires_at = e.new_expires_at
			RETURNING g.id
		)
		UPDATE role_based_access_control.access_grant_extensions
		SET undone_at = NOW()
		WHERE tenant_id = $1 AND batch_id = $2 AND grant_id IN (SELECT id FROM restored);
	`

	FlowRevokeGuestGrant = `
		UPDATE role_based_access_control.access_grants
		SET status = 'REVOKED', revoked_by = $3, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND status = 'ACTIVE' AND role <> $4;
	`
)
