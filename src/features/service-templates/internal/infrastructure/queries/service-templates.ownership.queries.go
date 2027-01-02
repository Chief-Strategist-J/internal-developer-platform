/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TEMPLATE OWNERSHIP QUERIES

  - Records whose owner names a member, and the handover of one record.
*/
package queries

const (
	ListOwnedTemplate = `SELECT id, name || ' ' || semver FROM service_templates.service_templates
		WHERE tenant_id = $1 AND lower(owner_group) = ANY($2)  ORDER BY 2, 1`
	ReassignTemplateOwner = `UPDATE service_templates.service_templates SET owner_group = $3, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND lower(owner_group) = ANY($4)`
)
