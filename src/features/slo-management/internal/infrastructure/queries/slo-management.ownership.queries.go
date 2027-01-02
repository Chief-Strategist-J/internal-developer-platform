/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO OWNERSHIP QUERIES

  - Records whose owner names a member, and the handover of one record.
*/
package queries

const (
	ListOwnedSLO = `SELECT id, service_name || ' / ' || name FROM slo_management.slo_definitions
		WHERE tenant_id = $1 AND lower(owner_group) = ANY($2)  ORDER BY 2, 1`
	ReassignSLOOwner = `UPDATE slo_management.slo_definitions SET owner_group = $3, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND lower(owner_group) = ANY($4)`
)
