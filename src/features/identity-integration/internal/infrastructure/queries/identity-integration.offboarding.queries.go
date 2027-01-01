/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OFFBOARDING QUERIES (V.3 role 10)

 1. Role:
    - Parameterized queries for offboarding records and the due scan.
 2. Invariants:
    - A scheduled record is replaced only after it leaves SCHEDULED; zero inline comments below header.
*/
package queries

const (
	offboardingColumns = `id, user_id, status, execute_at, transfers, failed_step, failure, cancel_reason, created_by, version`

	SelectOffboarding = `
		SELECT ` + offboardingColumns + `
		FROM identity_integration.identity_offboardings WHERE tenant_id = $1 AND user_id = $2`

	UpsertOffboarding = `
		INSERT INTO identity_integration.identity_offboardings (tenant_id, id, user_id, status, execute_at, transfers, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (tenant_id, user_id)
		DO UPDATE SET status = EXCLUDED.status, execute_at = EXCLUDED.execute_at, transfers = EXCLUDED.transfers,
		              created_by = EXCLUDED.created_by, failed_step = '', failure = '', cancel_reason = '',
		              version = identity_offboardings.version + 1, updated_at = NOW()
		WHERE identity_offboardings.status <> 'SCHEDULED'
		RETURNING version`

	UpdateOffboarding = `
		UPDATE identity_integration.identity_offboardings
		SET status = $3, failed_step = $4, failure = $5, cancel_reason = $6, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND user_id = $2 AND version = $7
		RETURNING version`

	SelectDueOffboardings = `
		SELECT tenant_id, user_id
		FROM identity_integration.identity_offboardings
		WHERE status = 'SCHEDULED' AND execute_at <= NOW() ORDER BY execute_at`

	SelectMemberTitle = `
		SELECT title, manager_id FROM identity_integration.identity_member_profiles WHERE tenant_id = $1 AND user_id = $2`
)
