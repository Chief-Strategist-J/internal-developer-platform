/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRAPROJECT OWNERSHIP QUERIES

  - Records whose owner names a member, and the handover of one record.
*/
package queries

const (
	ListOwnedInfraProject = `SELECT id, name FROM infrastructure_as_code.infrastructure_projects
		WHERE tenant_id = $1 AND lower(owner_team) = ANY($2) AND status <> 'ARCHIVED' ORDER BY 2, 1`
	ReassignInfraProjectOwner = `UPDATE infrastructure_as_code.infrastructure_projects SET owner_team = $3, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND lower(owner_team) = ANY($4)`
)
