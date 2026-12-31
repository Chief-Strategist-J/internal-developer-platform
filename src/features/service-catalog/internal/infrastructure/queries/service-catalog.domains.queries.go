/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE CATALOG APP DOMAINS & SSL QUERIES (V.3 role 10, SQL-0)

 1. Role:
    - Holds SQL statements for app_domains, ssl_certificates, async_operations, and outbox.
 2. Invariants:
    - Zero inline SQL outside queries package (SQL-0).
    - Zero inline comments below this header.
*/
package queries

const (
	InsertDomainOutbox = `
		INSERT INTO service_catalog.outbox (
			id, tenant_id, aggregate_type, aggregate_id, aggregate_version, event_type, schema_version, payload, headers
		) VALUES ($1::uuid, $2, $3, $4, 1, $5, 'v1', $6::jsonb, $7::jsonb)`

	InsertDomainAsyncOp = `
		INSERT INTO service_catalog.async_operations (
			tenant_id, id, kind, status, resource_type, resource_id, status_url, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`

	CountDomainsForApp = `
		SELECT COUNT(*) FROM service_catalog.app_domains
		WHERE tenant_id = $1 AND app_id = $2`

	ClearPrimaryDomainForAppEnv = `
		UPDATE service_catalog.app_domains
		SET primary_domain = FALSE, updated_at = NOW()
		WHERE tenant_id = $1 AND app_id = $2 AND environment = $3 AND primary_domain = TRUE`

	InsertAppDomain = `
		INSERT INTO service_catalog.app_domains (
			tenant_id, id, app_id, hostname, environment, target_port, status,
			verification_json, ssl_json, primary_domain, redirect_to_https, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,NULLIF($9,'null')::jsonb,$10,$11,$12,$13,$14)`

	SelectAppDomainByID = `
		SELECT tenant_id, id, app_id, hostname, environment, target_port, status,
		       verification_json, ssl_json, primary_domain, redirect_to_https, version, created_at, updated_at
		FROM service_catalog.app_domains
		WHERE tenant_id = $1 AND app_id = $2 AND id = $3
		LIMIT 1`

	ListAppDomainsCursor = `
		SELECT tenant_id, id, app_id, hostname, environment, target_port, status,
		       verification_json, ssl_json, primary_domain, redirect_to_https, version, created_at, updated_at
		FROM service_catalog.app_domains
		WHERE tenant_id = $1 AND app_id = $2
		  AND ($3 = '' OR environment = $3)
		  AND ($4 = '' OR status = $4)
		  AND ($5 = '' OR id > $5)
		ORDER BY id ASC
		LIMIT $6`

	UpdateAppDomainOptimistic = `
		UPDATE service_catalog.app_domains
		SET target_port = $4,
		    primary_domain = $5,
		    redirect_to_https = $6,
		    status = $7,
		    verification_json = $8::jsonb,
		    ssl_json = NULLIF($9,'null')::jsonb,
		    version = version + 1,
		    updated_at = $10
		WHERE tenant_id = $1 AND app_id = $2 AND id = $3 AND version = $11
		RETURNING version`

	DeleteCertificateByDomain = `
		DELETE FROM service_catalog.ssl_certificates
		WHERE tenant_id = $1 AND domain_id = $2`

	DeleteAppDomainOptimistic = `
		DELETE FROM service_catalog.app_domains
		WHERE tenant_id = $1 AND app_id = $2 AND id = $3 AND version = $4`

	UpsertDomainCertificate = `
		INSERT INTO service_catalog.ssl_certificates (
			tenant_id, id, domain_id, status, issuer, challenge, san_json, custom_secret_ref,
			not_before, not_after, fingerprint_sha256, auto_renew, last_renewal_at, failure_message, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,NULLIF($8,''),$9,$10,NULLIF($11,''),$12,$13,$14,NOW(),NOW())
		ON CONFLICT (tenant_id, domain_id) DO UPDATE SET
			status = EXCLUDED.status,
			issuer = EXCLUDED.issuer,
			challenge = EXCLUDED.challenge,
			san_json = EXCLUDED.san_json,
			custom_secret_ref = EXCLUDED.custom_secret_ref,
			not_before = EXCLUDED.not_before,
			not_after = EXCLUDED.not_after,
			fingerprint_sha256 = EXCLUDED.fingerprint_sha256,
			auto_renew = EXCLUDED.auto_renew,
			last_renewal_at = EXCLUDED.last_renewal_at,
			failure_message = EXCLUDED.failure_message,
			updated_at = NOW()`

	SyncDomainSSLSummary = `
		UPDATE service_catalog.app_domains
		SET ssl_json = $4::jsonb, status = CASE WHEN $5 = 'ISSUED' THEN 'ACTIVE' ELSE status END, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND ($3 = '' OR TRUE)`

	SelectCertificateByDomain = `
		SELECT c.tenant_id, c.id, c.domain_id, c.status, c.issuer, c.challenge, c.san_json,
		       c.not_before, c.not_after, COALESCE(c.fingerprint_sha256,''), c.auto_renew, c.last_renewal_at, c.failure_message
		FROM service_catalog.ssl_certificates c
		JOIN service_catalog.app_domains d ON d.tenant_id = c.tenant_id AND d.id = c.domain_id
		WHERE c.tenant_id = $1 AND d.app_id = $2 AND c.domain_id = $3
		LIMIT 1`
)

const (
	RelayReadScope  = `SET LOCAL ROLE svc_platform_worker; SELECT set_config('app.statement_scope', 'platform', true)`
	RelayResetScope = `RESET ROLE; SELECT set_config('app.statement_scope', '', true)`
	RelaySelect     = `SELECT id::text, tenant_id, event_type, aggregate_type || '/' || aggregate_id, payload::text, occurred_at, headers::text
	FROM service_catalog.outbox
	WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, occurred_at, id LIMIT $1`
	RelayTenantScope = `SELECT set_config('role', 'svc_service_catalog', true), set_config('app.current_tenant_id', $1, true)`
	RelayMark        = `UPDATE service_catalog.outbox SET published_at = now() WHERE tenant_id = $1 AND id = $2::uuid`

	RelayFail = `UPDATE service_catalog.outbox SET attempts = attempts + 1 WHERE tenant_id = $1 AND id = $2::uuid RETURNING attempts`
)
