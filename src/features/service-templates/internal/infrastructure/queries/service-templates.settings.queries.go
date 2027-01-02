/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES SETTINGS QUERIES

  - The upsert applies only when the stored version is the one read.
*/
package queries

const (
	PolicySettingsGet = `SELECT settings, version FROM service_templates.policy_settings WHERE tenant_id = $1`

	PolicySettingsEnsureTenant = `INSERT INTO service_templates.tenant_ref (tenant_id) VALUES ($1) ON CONFLICT (tenant_id) DO NOTHING`

	PolicySettingsPut = `INSERT INTO service_templates.policy_settings AS p (tenant_id, settings) VALUES ($1, $2)
	ON CONFLICT (tenant_id) DO UPDATE SET settings = $2, version = p.version + 1
	WHERE p.version = $3 RETURNING version`
)
