/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY REGISTRY QUERIES (V.3 role 10, SQL-0)

 1. Role:
    - Holds all SQL statements for container registries and cataloged registry images.
 2. Invariants:
    - All statements execute inside tenant-scoped RLS transactions with tenant_id filter.
    - Zero inline comments below this header.
*/
package queries

const (
	CountTenantRegistries = `
		SELECT COUNT(*)
		FROM image_security.registries
		WHERE tenant_id = $1`

	ClearDefaultRegistryForTenant = `
		UPDATE image_security.registries
		SET is_default = FALSE, updated_at = NOW()
		WHERE tenant_id = $1 AND is_default = TRUE`

	InsertRegistry = `
		INSERT INTO image_security.registries (
			tenant_id, id, name, type, url, namespace, auth_type,
			credential_ref, has_credentials, status, is_default,
			last_tested_at, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9,$10,$11,$12,$13,$14,$15)`

	SelectRegistryByID = `
		SELECT tenant_id, id, name, type, url, namespace, auth_type,
		       COALESCE(credential_ref, ''), has_credentials, status, is_default,
		       last_tested_at, version, created_at, updated_at
		FROM image_security.registries
		WHERE tenant_id = $1 AND id = $2
		LIMIT 1`

	ListRegistriesCursor = `
		SELECT tenant_id, id, name, type, url, namespace, auth_type,
		       COALESCE(credential_ref, ''), has_credentials, status, is_default,
		       last_tested_at, version, created_at, updated_at
		FROM image_security.registries
		WHERE tenant_id = $1
		  AND ($2 = '' OR type = $2)
		  AND ($3 = '' OR id > $3)
		ORDER BY id ASC
		LIMIT $4`

	UpdateRegistryOptimistic = `
		UPDATE image_security.registries
		SET name = $4,
		    url = $5,
		    namespace = $6,
		    auth_type = $7,
		    credential_ref = NULLIF($8, ''),
		    has_credentials = $9,
		    status = $10,
		    is_default = $11,
		    version = version + 1,
		    updated_at = $12
		WHERE tenant_id = $1 AND id = $2 AND version = $3
		RETURNING version`

	DeleteRegistryOptimistic = `
		DELETE FROM image_security.registries
		WHERE tenant_id = $1 AND id = $2 AND version = $3`

	UpdateRegistryTestStatus = `
		UPDATE image_security.registries
		SET status = $3,
		    last_tested_at = $4,
		    version = version + 1,
		    updated_at = $4
		WHERE tenant_id = $1 AND id = $2`

	CountImagesByRegistry = `
		SELECT COUNT(*)
		FROM image_security.images
		WHERE tenant_id = $1 AND registry_id = $2`

	SelectRegistryImageByID = `
		SELECT tenant_id, id, registry_id, repository, digest, tags_json,
		       size_bytes, COALESCE(os, ''), COALESCE(architecture, ''), pushed_at,
		       COALESCE(app_id, ''), COALESCE(build_id, ''), signed,
		       scan_status, scan_critical, scan_high, scan_medium, scan_low, scanned_at, created_at
		FROM image_security.images
		WHERE tenant_id = $1 AND id = $2
		LIMIT 1`

	ListRegistryImagesCursor = `
		SELECT tenant_id, id, registry_id, repository, digest, tags_json,
		       size_bytes, COALESCE(os, ''), COALESCE(architecture, ''), pushed_at,
		       COALESCE(app_id, ''), COALESCE(build_id, ''), signed,
		       scan_status, scan_critical, scan_high, scan_medium, scan_low, scanned_at, created_at
		FROM image_security.images
		WHERE tenant_id = $1
		  AND ($2 = '' OR registry_id = $2)
		  AND ($3 = '' OR repository = $3)
		  AND ($4 = '' OR app_id = $4)
		  AND ($5 = '' OR digest = $5)
		  AND ($6 = '' OR id > $6)
		ORDER BY id ASC
		LIMIT $7`
)
