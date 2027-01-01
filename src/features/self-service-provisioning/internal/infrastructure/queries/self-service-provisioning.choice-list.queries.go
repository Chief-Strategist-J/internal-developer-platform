/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT CHOICE LIST QUERIES

 1. Role:
    - SQL for self_service_provisioning.choice_lists.
 2. Invariants:
    - Zero inline comments below this header.
*/
package queries

const (
	SelectChoiceListsSQL = `
		SELECT list_key, list_values, version, updated_at
		FROM self_service_provisioning.choice_lists
		WHERE tenant_id = $1
		ORDER BY list_key
	`

	UpsertChoiceListSQL = `
		INSERT INTO self_service_provisioning.choice_lists (tenant_id, list_key, list_values)
		VALUES ($1, $2, $3::jsonb)
		ON CONFLICT (tenant_id, list_key) DO UPDATE SET
			list_values = EXCLUDED.list_values, updated_at = NOW(), version = choice_lists.version + 1
		WHERE self_service_provisioning.choice_lists.version = $4
		RETURNING version, updated_at
	`
)
