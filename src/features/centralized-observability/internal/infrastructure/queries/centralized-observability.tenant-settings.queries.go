/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT SETTINGS QUERIES

  - Upserts apply only when the stored version is the one read.
*/
package queries

const (
	TelemetryAddressesGet = `SELECT loki_url, tempo_url, prometheus_url, version
	FROM centralized_observability.telemetry_addresses WHERE tenant_id = $1`

	TelemetryAddressesPut = `INSERT INTO centralized_observability.telemetry_addresses AS t
	(tenant_id, loki_url, tempo_url, prometheus_url) VALUES ($1, $2, $3, $4)
	ON CONFLICT (tenant_id) DO UPDATE SET loki_url = $2, tempo_url = $3, prometheus_url = $4, version = t.version + 1
	WHERE t.version = $5 RETURNING version`

	CheckDefaultsGet = `SELECT tenant_id, period_seconds, timeout_seconds, failure_threshold, success_threshold, tcp_port, version
	FROM centralized_observability.check_defaults WHERE tenant_id = $1`

	CheckDefaultsPut = `INSERT INTO centralized_observability.check_defaults AS d
	(tenant_id, period_seconds, timeout_seconds, failure_threshold, success_threshold, tcp_port) VALUES ($1, $2, $3, $4, $5, $6)
	ON CONFLICT (tenant_id) DO UPDATE SET period_seconds = $2, timeout_seconds = $3, failure_threshold = $4,
	success_threshold = $5, tcp_port = $6, version = d.version + 1
	WHERE d.version = $7 RETURNING version`

	CheckDefaultsAll = `SELECT tenant_id, period_seconds, timeout_seconds, failure_threshold, success_threshold, tcp_port, version
	FROM centralized_observability.check_defaults WHERE tenant_id > $1 ORDER BY tenant_id LIMIT $2`
)
