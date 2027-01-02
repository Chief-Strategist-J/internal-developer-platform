/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APPLICATION OWNERSHIP QUERIES

  - Records whose owner names a member, and the handover of one record.
*/
package queries

const (
	ListOwnedApplication = `SELECT id, name FROM deployment_orchestrator.applications
		WHERE tenant_id = $1 AND lower(owner_team) = ANY($2) AND status <> 'ARCHIVED' ORDER BY 2, 1`
	ReassignApplicationOwner = `UPDATE deployment_orchestrator.applications SET owner_team = $3, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND lower(owner_team) = ANY($4)`
)
