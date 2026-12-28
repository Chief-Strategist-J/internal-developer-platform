package queries

const (
	SetActor = `SELECT set_config('app.actor_id', $1, true)`

	SelectDNSSettings = `
		SELECT requests_per_second, route53_signing_region, reconcile_after_seconds, reconcile_batch_size, version
		FROM service_catalog.dns_settings WHERE tenant_id = $1`

	InsertDNSSettings = `
		INSERT INTO service_catalog.dns_settings (
			tenant_id, requests_per_second, route53_signing_region, reconcile_after_seconds, reconcile_batch_size
		) VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (tenant_id) DO NOTHING RETURNING version`

	UpdateDNSSettings = `
		UPDATE service_catalog.dns_settings SET requests_per_second = $2, route53_signing_region = $3,
			reconcile_after_seconds = $4, reconcile_batch_size = $5, version = version + 1
		WHERE tenant_id = $1 AND version = $6 RETURNING version`

	ListUnsettledDNSRecords = `
		SELECT s.tenant_id, r.domain_id, r.public_id
		FROM service_catalog.dns_settings s
		CROSS JOIN LATERAL (
			SELECT domain_id, public_id FROM service_catalog.domain_dns_records
			WHERE tenant_id = s.tenant_id AND state IN ('PENDING', 'PENDING_CONFIRMATION', 'DELETE_PENDING')
				AND updated_at <= now() - make_interval(secs => s.reconcile_after_seconds)
			ORDER BY updated_at, public_id LIMIT s.reconcile_batch_size
		) r`
)
