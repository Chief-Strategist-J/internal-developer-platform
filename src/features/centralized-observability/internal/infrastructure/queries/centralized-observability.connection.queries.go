/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MONITORING CONNECTION SQL (V.3 role 12)

  - Every statement is bound to the tenant; row level security enforces the same.
  - Zero inline comments below this header.
*/
package queries

const connectionColumns = `id, public_id, tenant_id, source, base_url, secret_ref, version, updated_at`

const (
	ConnectionEnsureTenant = `INSERT INTO centralized_observability.tenant_ref (tenant_id) VALUES ($1) ON CONFLICT (tenant_id) DO NOTHING`
	ConnectionList         = `SELECT ` + connectionColumns + ` FROM centralized_observability.connections WHERE tenant_id = $1 AND deleted_at IS NULL ORDER BY source`
	ConnectionFind         = `SELECT ` + connectionColumns + ` FROM centralized_observability.connections WHERE tenant_id = $1 AND source = $2 AND deleted_at IS NULL`
	ConnectionInsert       = `INSERT INTO centralized_observability.connections (id, public_id, tenant_id, source, base_url, secret_ref) VALUES ($1, $2, $3, $4, $5, $6)`
	ConnectionUpdate       = `UPDATE centralized_observability.connections SET base_url = $3, secret_ref = $4, version = version + 1, updated_at = NOW() WHERE tenant_id = $1 AND source = $2 AND version = $5 AND deleted_at IS NULL`
	ConnectionDelete       = `UPDATE centralized_observability.connections SET deleted_at = NOW(), updated_at = NOW(), version = version + 1 WHERE tenant_id = $1 AND source = $2 AND version = $3 AND deleted_at IS NULL RETURNING secret_ref`
)
