package queries

const networkDomainColumns = `d.id, COALESCE(d.app_id,''), d.hostname, d.environment, d.target_port, d.status, COALESCE(d.dns_provider,''), COALESCE(d.dns_zone_ref,''), COALESCE(d.cloud_connection_public_id,''), COALESCE(d.gateway_public_id,''), d.primary_domain, d.redirect_to_https, d.version, d.created_at, d.updated_at, d.verification_json`

const dnsRecordColumns = `public_id, domain_id, record_type, record_name, ttl_seconds, ownership, state, version,
		ARRAY(SELECT v.value FROM service_catalog.domain_dns_record_values v WHERE v.tenant_id = r.tenant_id AND v.record_id = r.id ORDER BY v.position)`

const (
	InsertNetworkDomain = `
		INSERT INTO service_catalog.app_domains (
			tenant_id, id, app_id, hostname, environment, target_port, status, verification_json, primary_domain,
			redirect_to_https, dns_provider, dns_zone_ref, cloud_connection_public_id, version, created_at, updated_at
		) VALUES ($1,$2,NULLIF($3,''),$4,$5,$6,$7,$8::jsonb,$9,$10,$11,$12,NULLIF($13,''),$14,$15,$15)`

	SelectNetworkDomain = `SELECT ` + networkDomainColumns + `
		FROM service_catalog.app_domains d WHERE d.tenant_id = $1 AND d.id = $2`

	ListNetworkDomains = `SELECT ` + networkDomainColumns + `
		FROM service_catalog.app_domains d
		WHERE d.tenant_id = $1 AND ($2 = '' OR d.id > $2)
		ORDER BY d.id LIMIT $3`

	UpdateNetworkDomain = `
		UPDATE service_catalog.app_domains SET
			target_port = $3, status = $4, verification_json = $5::jsonb, primary_domain = $6, redirect_to_https = $7,
			dns_provider = NULLIF($8,''), dns_zone_ref = NULLIF($9,''), cloud_connection_public_id = NULLIF($10,''),
			gateway_public_id = NULLIF($11,''), version = version + 1, updated_at = now()
		WHERE tenant_id = $1 AND id = $2 AND version = $12
		RETURNING version, updated_at`

	LockNetworkDomain = `SELECT version FROM service_catalog.app_domains WHERE tenant_id = $1 AND id = $2 FOR UPDATE`

	CountPublishedRecords = `
		SELECT COUNT(*) FROM service_catalog.domain_dns_records
		WHERE tenant_id = $1 AND domain_id = $2 AND ownership = 'PLATFORM' AND version > 1 AND state <> 'FAILED'`

	DeleteDomainRecordValues = `
		DELETE FROM service_catalog.domain_dns_record_values v USING service_catalog.domain_dns_records r
		WHERE r.tenant_id = v.tenant_id AND r.id = v.record_id AND r.tenant_id = $1 AND r.domain_id = $2`

	DeleteDomainRecords = `DELETE FROM service_catalog.domain_dns_records WHERE tenant_id = $1 AND domain_id = $2`

	DeleteNetworkDomain = `DELETE FROM service_catalog.app_domains WHERE tenant_id = $1 AND id = $2 AND version = $3`

	SelectDomainCertificateStatus = `
		SELECT COALESCE(c.status,'NONE'), c.not_after, COALESCE(c.failure_message,'')
		FROM service_catalog.app_domains d
		LEFT JOIN service_catalog.ssl_certificates c ON c.tenant_id = d.tenant_id AND c.domain_id = d.id
		WHERE d.tenant_id = $1 AND d.id = $2`

	InsertDNSRecord = `
		INSERT INTO service_catalog.domain_dns_records (
			tenant_id, id, public_id, domain_id, record_name, record_type, ttl_seconds, ownership, state
		) VALUES ($1,$2::uuid,$3,$4,$5,$6,$7,$8,$9)`

	InsertDNSRecordValue = `
		INSERT INTO service_catalog.domain_dns_record_values (tenant_id, record_id, position, value)
		SELECT r.tenant_id, r.id, $3, $4 FROM service_catalog.domain_dns_records r
		WHERE r.tenant_id = $1 AND r.public_id = $2`

	SelectDNSRecord = `SELECT ` + dnsRecordColumns + `
		FROM service_catalog.domain_dns_records r WHERE r.tenant_id = $1 AND r.domain_id = $2 AND r.public_id = $3`

	ListDNSRecords = `SELECT ` + dnsRecordColumns + `
		FROM service_catalog.domain_dns_records r
		WHERE r.tenant_id = $1 AND r.domain_id = $2 AND ($3 = '' OR r.public_id > $3)
		ORDER BY r.public_id LIMIT $4`

	UpdateDNSRecord = `
		UPDATE service_catalog.domain_dns_records SET ttl_seconds = $3, state = $4, version = version + 1
		WHERE tenant_id = $1 AND public_id = $2 AND version = $5
		RETURNING version`

	DeleteOneRecordValues = `
		DELETE FROM service_catalog.domain_dns_record_values v USING service_catalog.domain_dns_records r
		WHERE r.tenant_id = v.tenant_id AND r.id = v.record_id AND r.tenant_id = $1 AND r.public_id = $2`

	DeleteDNSRecord = `DELETE FROM service_catalog.domain_dns_records WHERE tenant_id = $1 AND public_id = $2 AND version = $3`
)
