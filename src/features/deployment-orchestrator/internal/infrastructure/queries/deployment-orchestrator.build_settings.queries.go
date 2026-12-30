/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD SETTINGS SQL (V.3 role 10, DC-12)

 1. Role:
    - Holds the SQL for the per-tenant build settings overrides.
 2. Invariants:
    - Zero inline SQL in adapters; zero inline comments below this header.
*/
package queries

const (
	GetBuildSettings = `SELECT COALESCE(image_repository_prefix, ''), keep_images, version
		FROM deployment_orchestrator.build_settings WHERE tenant_id = $1`
	InsertBuildSettings = `INSERT INTO deployment_orchestrator.build_settings (tenant_id, image_repository_prefix, keep_images)
		VALUES ($1, NULLIF($2, ''), $3) ON CONFLICT (tenant_id) DO NOTHING`
	UpdateBuildSettings = `UPDATE deployment_orchestrator.build_settings
		SET image_repository_prefix = COALESCE(NULLIF($2, ''), image_repository_prefix), keep_images = COALESCE($4, keep_images), version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND version = $3`
)
