/*
ALGORITHM & ARCHITECTURE BLUEPRINT: UPTIME QUERIES (V.3 role 12, BR-UPT-01)

 1. Role:
    - Settings reads and writes, the worker rollup and the bar read.
 2. Invariants:
    - A rollup never shrinks when raw results were already pruned. Zero inline comments below this header.
*/
package queries

const (
	OverviewSettingsGet = `SELECT host_alert_percent, host_top_n, slow_ratio_percent, region_degraded_percent
	FROM centralized_observability.overview_settings WHERE tenant_id = $1`
	OverviewSettingsPut = `INSERT INTO centralized_observability.overview_settings
	(tenant_id, host_alert_percent, host_top_n, slow_ratio_percent, region_degraded_percent) VALUES ($1, $2, $3, $4, $5)
	ON CONFLICT (tenant_id) DO UPDATE SET host_alert_percent = $2, host_top_n = $3, slow_ratio_percent = $4, region_degraded_percent = $5`

	UptimeRollup = `INSERT INTO centralized_observability.daily_uptime_rollups AS d
	(tenant_id, service_id, day_utc, total_checks, failed_checks, slow_checks, downtime_seconds, p95_latency_ms)
	SELECT h.tenant_id, r.body->>'serviceName', (h.checked_at AT TIME ZONE 'UTC')::date, COUNT(*),
	COUNT(*) FILTER (WHERE NOT h.success),
	COUNT(*) FILTER (WHERE h.duration_seconds * 1000 > COALESCE(s.ms, NULLIF((r.body->>'degradedLatencyMs')::int, 0))),
	COALESCE(SUM((r.body->>'periodSeconds')::int) FILTER (WHERE NOT h.success), 0),
	percentile_cont(0.95) WITHIN GROUP (ORDER BY h.duration_seconds) * 1000
	FROM centralized_observability.health_check_results h
	JOIN centralized_observability.operation_resources r ON r.tenant_id = h.tenant_id AND r.id = h.check_id
	LEFT JOIN jsonb_to_recordset($2::jsonb) AS s(tenant_id text, service text, ms int)
	  ON s.tenant_id = h.tenant_id AND s.service = r.body->>'serviceName'
	WHERE h.checked_at >= $1 AND COALESCE(r.body->>'serviceName', '') <> ''
	GROUP BY 1, 2, 3
	ON CONFLICT (tenant_id, service_id, day_utc) DO UPDATE SET total_checks = EXCLUDED.total_checks,
	failed_checks = EXCLUDED.failed_checks, slow_checks = EXCLUDED.slow_checks,
	downtime_seconds = EXCLUDED.downtime_seconds, p95_latency_ms = EXCLUDED.p95_latency_ms
	WHERE EXCLUDED.total_checks >= d.total_checks`

	UptimeCheckedServices = `SELECT DISTINCT h.tenant_id, r.body->>'serviceName'
	FROM centralized_observability.health_check_results h
	JOIN centralized_observability.operation_resources r ON r.tenant_id = h.tenant_id AND r.id = h.check_id
	WHERE h.checked_at >= $1 AND COALESCE(r.body->>'serviceName', '') <> ''`

	UptimeList = `SELECT service_id, day_utc, total_checks, failed_checks, slow_checks, downtime_seconds, p95_latency_ms
	FROM centralized_observability.daily_uptime_rollups WHERE tenant_id = $1 AND day_utc >= $2`
)
