/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT SQL (V.3 role 12)

 1. Role:
    - All statements of the feature; every one is tenant predicated and runs under row level security.
*/
package queries

const serverCols = `tenant_id, id, name, host, port, username, host_key, fingerprint, trusted, created_at, web_server, active_web_server, kubernetes, collect_logs, discover_on_trust, set_up_on_trust`

const (
	SelectServers = `SELECT ` + serverCols + ` FROM server_deployment.servers WHERE tenant_id = $1
		AND ($2 = '' OR (created_at, id) > (SELECT created_at, id FROM server_deployment.servers WHERE tenant_id = $1 AND id = $2))
		ORDER BY created_at, id LIMIT $3`
	SelectServer = `SELECT ` + serverCols + ` FROM server_deployment.servers WHERE tenant_id = $1 AND id = $2`
	InsertServer = `INSERT INTO server_deployment.servers (` + serverCols + `) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`
	TrustServer  = `UPDATE server_deployment.servers SET trusted = true, discover_on_trust = false, set_up_on_trust = false WHERE tenant_id = $1 AND id = $2`
	DeleteServer = `DELETE FROM server_deployment.servers WHERE tenant_id = $1 AND id = $2
		AND NOT EXISTS (SELECT 1 FROM server_deployment.setup_runs r WHERE r.tenant_id = $1 AND r.server_id = $2 AND r.status = 'RUNNING')`
	SetActiveWeb = `UPDATE server_deployment.servers SET active_web_server = $3, kubernetes = kubernetes OR $4 WHERE tenant_id = $1 AND id = $2`
)

const appSelect = `SELECT a.tenant_id, a.id, a.server_id, a.name, a.repository_id, a.dockerfile, a.container_port, a.hostname, a.created_at,
	a.cert_expires_at, a.cert_error, a.dns_provider, a.dns_zone, a.dns_connection, a.dns_type, a.dns_value,
	COALESCE((SELECT status FROM server_deployment.releases r WHERE r.tenant_id = a.tenant_id AND r.app_id = a.id ORDER BY created_at DESC, id DESC LIMIT 1), ''),
	COALESCE((SELECT commit_sha FROM server_deployment.releases r WHERE r.tenant_id = a.tenant_id AND r.app_id = a.id AND r.status = 'LIVE'), ''),
	(SELECT host FROM server_deployment.servers s WHERE s.tenant_id = a.tenant_id AND s.id = a.server_id),
	(SELECT active_web_server FROM server_deployment.servers s WHERE s.tenant_id = a.tenant_id AND s.id = a.server_id),
	COALESCE((SELECT host_port FROM server_deployment.releases r WHERE r.tenant_id = a.tenant_id AND r.app_id = a.id AND r.status = 'LIVE'), 0),
	COALESCE((SELECT runtime FROM server_deployment.releases r WHERE r.tenant_id = a.tenant_id AND r.app_id = a.id AND r.status = 'LIVE'), '')
	FROM server_deployment.apps a WHERE a.tenant_id = $1`

const releaseCols = `tenant_id, id, app_id, commit_sha, image, reuse_image, host_port, status, failure, created_at, source, run_id, runtime, image_ref`

const (
	SelectApps = appSelect + ` AND ($2 = '' OR (a.name, a.id) > (SELECT name, id FROM server_deployment.apps WHERE tenant_id = $1 AND id = $2))
		ORDER BY a.name, a.id LIMIT $3`
	SelectApp = appSelect + ` AND a.id = $2`
	InsertApp = `INSERT INTO server_deployment.apps (tenant_id, id, server_id, name, repository_id, dockerfile, container_port, hostname, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`
	DeleteApp = `DELETE FROM server_deployment.apps WHERE tenant_id = $1 AND id = $2
		AND NOT EXISTS (SELECT 1 FROM server_deployment.releases r WHERE r.tenant_id = $1 AND r.app_id = $2 AND r.status = 'DEPLOYING')`

	SelectReleases = `SELECT ` + releaseCols + `, '' FROM server_deployment.releases WHERE tenant_id = $1 AND app_id = $2
		AND ($3 = '' OR (created_at, id) < (SELECT created_at, id FROM server_deployment.releases WHERE tenant_id = $1 AND id = $3))
		ORDER BY created_at DESC, id DESC LIMIT $4`
	SelectRelease  = `SELECT ` + releaseCols + `, log FROM server_deployment.releases WHERE tenant_id = $1 AND id = $2`
	InsertRelease  = `INSERT INTO server_deployment.releases (` + releaseCols + `) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`
	AppendLog      = `UPDATE server_deployment.releases SET log = right(log || $3, $4) WHERE tenant_id = $1 AND id = $2`
	SupersedeLive  = `UPDATE server_deployment.releases SET status = 'SUPERSEDED' WHERE tenant_id = $1 AND app_id = $2 AND status = 'LIVE'`
	PromoteRelease = `UPDATE server_deployment.releases SET status = 'LIVE', host_port = $3, runtime = $4, finished_at = now() WHERE tenant_id = $1 AND id = $2 AND status = 'DEPLOYING'`
	FailRelease    = `UPDATE server_deployment.releases SET status = 'FAILED', failure = $3, finished_at = now() WHERE tenant_id = $1 AND id = $2 AND status = 'DEPLOYING'`
	ExpireStale    = `UPDATE server_deployment.releases SET status = 'FAILED', failure = 'deployment was interrupted or timed out', finished_at = now()
		WHERE tenant_id = $1 AND status = 'DEPLOYING' AND created_at < now() - make_interval(secs => $2)`

	ExpireStaleSetups = `UPDATE server_deployment.setup_runs SET status = 'FAILED', failure = 'setup was interrupted or timed out', finished_at = now()
		WHERE tenant_id = $1 AND status = 'RUNNING' AND created_at < now() - make_interval(secs => $2)`

	setupCols       = `tenant_id, id, server_id, web_server, status, failure, created_at, install_kubernetes`
	SelectSetupRuns = `SELECT ` + setupCols + `, '' FROM server_deployment.setup_runs WHERE tenant_id = $1 AND server_id = $2
		AND ($3 = '' OR (created_at, id) < (SELECT created_at, id FROM server_deployment.setup_runs WHERE tenant_id = $1 AND id = $3))
		ORDER BY created_at DESC, id DESC LIMIT $4`
	SelectSetupRun = `SELECT ` + setupCols + `, log FROM server_deployment.setup_runs WHERE tenant_id = $1 AND server_id = $2 AND id = $3`
	InsertSetupRun = `INSERT INTO server_deployment.setup_runs (` + setupCols + `) SELECT $1,$2,$3,$4,$5,$6,$7,$8
		WHERE NOT EXISTS (SELECT 1 FROM server_deployment.releases r JOIN server_deployment.apps a ON a.tenant_id = r.tenant_id AND a.id = r.app_id
		WHERE r.tenant_id = $1 AND a.server_id = $3 AND r.status = 'DEPLOYING')`
	AppendSetupLog = `UPDATE server_deployment.setup_runs SET log = right(log || $3, $4) WHERE tenant_id = $1 AND id = $2`
	FinishSetupRun = `UPDATE server_deployment.setup_runs SET status = $3, failure = $4, finished_at = now() WHERE tenant_id = $1 AND id = $2 AND status = 'RUNNING'`

	SelectLiveSites = `SELECT a.id, a.hostname, r.host_port, a.cert_expires_at IS NOT NULL FROM server_deployment.apps a
		JOIN server_deployment.releases r ON r.tenant_id = a.tenant_id AND r.app_id = a.id AND r.status = 'LIVE'
		WHERE a.tenant_id = $1 AND a.server_id = $2`
	SetCertificate = `UPDATE server_deployment.apps SET cert_expires_at = $3, cert_error = $4 WHERE tenant_id = $1 AND id = $2`
	SetDNS         = `UPDATE server_deployment.apps SET dns_provider = $3, dns_zone = $4, dns_connection = $5, dns_type = $6, dns_value = $7 WHERE tenant_id = $1 AND id = $2`

	// Held while a server's web server config is rewritten.
	LockSites       = `SELECT pg_advisory_xact_lock(hashtextextended($1 || '/' || $2, 0))`
	HasCertificates = `SELECT EXISTS (SELECT 1 FROM server_deployment.apps WHERE tenant_id = $1 AND cert_expires_at IS NOT NULL)`

	SelectSettings = `SELECT overrides, version FROM server_deployment.settings WHERE tenant_id = $1`
	InsertSettings = `INSERT INTO server_deployment.settings (tenant_id, overrides) VALUES ($1, $2) ON CONFLICT (tenant_id) DO NOTHING`
	UpdateSettings = `UPDATE server_deployment.settings SET overrides = $2, version = version + 1, updated_at = now() WHERE tenant_id = $1 AND version = $3`

	// The server row lock makes setup runs and deployments of one server mutually exclusive.
	LockServer    = `SELECT id FROM server_deployment.servers WHERE tenant_id = $1 AND id = $2 FOR UPDATE`
	LockAppServer = `SELECT s.id FROM server_deployment.servers s JOIN server_deployment.apps a ON a.tenant_id = s.tenant_id AND a.server_id = s.id WHERE a.tenant_id = $1 AND a.id = $2 FOR UPDATE OF s`
	SelectInSetup = `SELECT EXISTS (SELECT 1 FROM server_deployment.setup_runs WHERE tenant_id = $1 AND server_id = $2 AND status = 'RUNNING')`

	InsertOutbox = `INSERT INTO server_deployment.outbox_events (tenant_id, id, aggregate_type, aggregate_id, event_type, payload_json) VALUES ($1,$2,$3,$4,$5,$6)`

	RelayReadScope   = `SET LOCAL ROLE cdc_server_deployment`
	RelayResetScope  = `RESET ROLE`
	RelayTenantScope = `SELECT set_config('role', 'svc_server_deployment', true), set_config('app.current_tenant_id', $1, true)`
	RelaySelect      = `SELECT id, tenant_id, event_type, aggregate_type || '/' || aggregate_id, payload_json::text, occurred_at
		FROM server_deployment.outbox_events WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, occurred_at, id LIMIT $1`
	RelayMark = `UPDATE server_deployment.outbox_events SET published_at = now() WHERE tenant_id = $1 AND id = $2`
	RelayFail = `UPDATE server_deployment.outbox_events SET attempts = attempts + 1 WHERE tenant_id = $1 AND id = $2 RETURNING attempts`
)

const (
	discoveryCols = `tenant_id, id, server_id, status, failure, created_at`

	InsertDiscovery = `INSERT INTO server_deployment.discovery_jobs (` + discoveryCols + `) VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (tenant_id, server_id) WHERE status = 'RUNNING' DO NOTHING`
	FinishDiscovery  = `UPDATE server_deployment.discovery_jobs SET status = $3, failure = $4, sections = $5, finished_at = now() WHERE tenant_id = $1 AND id = $2 AND status = 'RUNNING'`
	SelectDiscovery  = `SELECT ` + discoveryCols + `, sections FROM server_deployment.discovery_jobs WHERE tenant_id = $1 AND server_id = $2 AND id = $3`
	LatestDiscovery  = `SELECT ` + discoveryCols + `, sections FROM server_deployment.discovery_jobs WHERE tenant_id = $1 AND server_id = $2 AND status = 'SUCCEEDED' ORDER BY created_at DESC, id DESC LIMIT 1`
	SelectDiscovered = `SELECT ` + discoveryCols + `, '[]'::jsonb FROM server_deployment.discovery_jobs WHERE tenant_id = $1 AND server_id = $2
		AND ($3 = '' OR (created_at, id) < (SELECT created_at, id FROM server_deployment.discovery_jobs WHERE tenant_id = $1 AND id = $3))
		ORDER BY created_at DESC, id DESC LIMIT $4`
	ExpireStaleDiscoveries = `UPDATE server_deployment.discovery_jobs SET status = 'FAILED', failure = 'the discovery did not finish in time', finished_at = now() WHERE tenant_id = $1 AND status = 'RUNNING' AND created_at < now() - make_interval(secs => $2)`
)

const (
	SelectActivity = `SELECT id, event_type, COALESCE(payload_json->>'actorId', ''), occurred_at FROM server_deployment.outbox_events
		WHERE tenant_id = $1 AND aggregate_type = 'server' AND aggregate_id = $2
		AND ($3 = '' OR (occurred_at, id) < (SELECT occurred_at, id FROM server_deployment.outbox_events WHERE tenant_id = $1 AND id = $3))
		ORDER BY occurred_at DESC, id DESC LIMIT $4`

	jobs = `WITH jobs AS (
		SELECT id, 'discovery' AS kind, server_id AS resource_id, status, failure, created_at, '' AS log FROM server_deployment.discovery_jobs WHERE tenant_id = $1
		UNION ALL SELECT id, 'setup', server_id, status, failure, created_at, log FROM server_deployment.setup_runs WHERE tenant_id = $1
		UNION ALL SELECT id, 'deployment', app_id, CASE status WHEN 'DEPLOYING' THEN 'RUNNING' WHEN 'FAILED' THEN 'FAILED' ELSE 'SUCCEEDED' END, failure, created_at, log
			FROM server_deployment.releases WHERE tenant_id = $1
		UNION ALL SELECT id, 'monitoring', server_id, CASE WHEN status IN ('EXECUTING', 'ROLLING_BACK') THEN 'RUNNING' WHEN status = 'FAILED' THEN 'FAILED' ELSE 'SUCCEEDED' END, failure, created_at, ''
			FROM server_deployment.monitoring_plans WHERE tenant_id = $1 AND status IN ('EXECUTING', 'EXECUTED', 'FAILED', 'ROLLING_BACK', 'ROLLED_BACK')) `
	jobCols = `id, kind, resource_id, status, failure, created_at`

	SelectJobs = jobs + `SELECT ` + jobCols + ` FROM jobs
		WHERE ($2 = '' OR (created_at, id) < (SELECT created_at, id FROM jobs WHERE id = $2))
		ORDER BY created_at DESC, id DESC LIMIT $3`
	SelectJob    = jobs + `SELECT ` + jobCols + ` FROM jobs WHERE id = $2`
	SelectJobLog = jobs + `SELECT log FROM jobs WHERE id = $2`

	RenameServer = `UPDATE server_deployment.servers SET name = COALESCE(NULLIF($3, ''), name), web_server = COALESCE(NULLIF($4, ''), web_server), collect_logs = COALESCE($5, collect_logs) WHERE tenant_id = $1 AND id = $2`
)

const (
	integrationCols    = `name, kind, monitors, spec, version`
	SelectIntegrations = `SELECT ` + integrationCols + ` FROM server_deployment.monitoring_integrations WHERE tenant_id = $1 AND name > $2 ORDER BY name LIMIT $3`
	SelectIntegration  = `SELECT ` + integrationCols + ` FROM server_deployment.monitoring_integrations WHERE tenant_id = $1 AND name = $2`
	InsertIntegration  = `INSERT INTO server_deployment.monitoring_integrations (tenant_id, name, kind, monitors, spec) VALUES ($1,$2,$3,$4,$5) ON CONFLICT (tenant_id, name) DO NOTHING`
	UpdateIntegration  = `UPDATE server_deployment.monitoring_integrations SET kind = $3, monitors = $4, spec = $5 WHERE tenant_id = $1 AND name = $2 AND version = $6`
	DeleteIntegration  = `DELETE FROM server_deployment.monitoring_integrations WHERE tenant_id = $1 AND name = $2 AND version = $3`

	planCols    = `id, server_id, discovery_id, status, items, warnings, failure, approved_by, version, created_at`
	InsertPlan  = `INSERT INTO server_deployment.monitoring_plans (tenant_id, id, server_id, discovery_id, status, items, warnings) VALUES ($1,$2,$3,$4,$5,$6,$7)`
	SelectPlan  = `SELECT ` + planCols + ` FROM server_deployment.monitoring_plans WHERE tenant_id = $1 AND id = $2`
	SelectPlans = `SELECT ` + planCols + ` FROM server_deployment.monitoring_plans WHERE tenant_id = $1
		AND ($2 = '' OR (created_at, id) < (SELECT created_at, id FROM server_deployment.monitoring_plans WHERE tenant_id = $1 AND id = $2))
		ORDER BY created_at DESC, id DESC LIMIT $3`
	UpdatePlan       = `UPDATE server_deployment.monitoring_plans SET status = $3, items = $4, failure = $5, approved_by = $6 WHERE tenant_id = $1 AND id = $2 AND version = $7`
	ExpireStalePlans = `UPDATE server_deployment.monitoring_plans SET status = 'FAILED', failure = 'execution was interrupted or timed out'
		WHERE tenant_id = $1 AND status IN ('EXECUTING', 'ROLLING_BACK') AND updated_at < now() - make_interval(secs => $2)`

	componentCols    = `id, server_id, plan_id, name, kind, spec, created_at`
	SelectComponents = `SELECT ` + componentCols + ` FROM server_deployment.monitoring_components WHERE tenant_id = $1 AND kind = $2 AND id > $3 ORDER BY id LIMIT $4`
	SelectComponent  = `SELECT ` + componentCols + ` FROM server_deployment.monitoring_components WHERE tenant_id = $1 AND kind = $2 AND id = $3`
	ServerComponents = `SELECT ` + componentCols + ` FROM server_deployment.monitoring_components WHERE tenant_id = $1 AND server_id = $2 ORDER BY name`
	UpsertComponent  = `INSERT INTO server_deployment.monitoring_components (tenant_id, id, server_id, plan_id, name, kind, spec) VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (tenant_id, server_id, name) DO UPDATE SET plan_id = EXCLUDED.plan_id, kind = EXCLUDED.kind, spec = EXCLUDED.spec`
	InsertComponent = `INSERT INTO server_deployment.monitoring_components (tenant_id, id, server_id, plan_id, name, kind, spec) VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (tenant_id, server_id, name) DO NOTHING`
	DeleteComponent = `DELETE FROM server_deployment.monitoring_components WHERE tenant_id = $1 AND server_id = $2 AND name = $3`

	InsertToken  = `INSERT INTO server_deployment.enrollment_tokens (tenant_id, id, server_id, token_hash, expires_at) VALUES ($1,$2,$3,$4,$5)`
	SelectToken  = `SELECT server_id FROM server_deployment.enrollment_tokens WHERE tenant_id = $1 AND token_hash = $2 AND used_at IS NULL AND expires_at > now()`
	ConsumeToken = `UPDATE server_deployment.enrollment_tokens SET used_at = now() WHERE tenant_id = $1 AND token_hash = $2 AND used_at IS NULL AND expires_at > now()`

	checkCols    = `id, server_id, application_id, type, target, period_seconds, timeout_seconds, failure_threshold, success_threshold, created_at`
	SelectChecks = `SELECT ` + checkCols + ` FROM server_deployment.application_health_checks WHERE tenant_id = $1 AND server_id = $2 AND application_id = $3 AND id > $4 ORDER BY id LIMIT $5`

	commandCols    = `id, server_id, plan_id, target, actor_id, command, succeeded, created_at`
	InsertCommand  = `INSERT INTO server_deployment.remote_commands (tenant_id, ` + commandCols + `) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`
	SelectCommands = `SELECT ` + commandCols + ` FROM server_deployment.remote_commands WHERE tenant_id = $1
		AND ($2 = '' OR server_id = $2) AND ($3 = '' OR target = $3)
		AND ($4 = '' OR (created_at, id) < (SELECT created_at, id FROM server_deployment.remote_commands WHERE tenant_id = $1 AND id = $4))
		ORDER BY created_at DESC, id DESC LIMIT $5`

	SelectEvents = `SELECT id, event_type, COALESCE(payload_json->>'actorId', ''), occurred_at FROM server_deployment.outbox_events
		WHERE tenant_id = $1 AND ($2 = '' OR aggregate_type = $2) AND ($3 = '' OR payload_json->>'subjectId' = $3)
		AND ($4 = '' OR (occurred_at, id) < (SELECT occurred_at, id FROM server_deployment.outbox_events WHERE tenant_id = $1 AND id = $4))
		ORDER BY occurred_at DESC, id DESC LIMIT $5`

	UntrustServer = `UPDATE server_deployment.servers SET trusted = false WHERE tenant_id = $1 AND id = $2`
)

const (
	DeleteCheck       = `DELETE FROM server_deployment.application_health_checks WHERE tenant_id = $1 AND server_id = $2 AND application_id = $3 AND id = $4`
	InsertCheck       = `INSERT INTO server_deployment.application_health_checks (tenant_id, id, server_id, application_id, type, target, period_seconds, timeout_seconds, failure_threshold, success_threshold, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`
	SelectCheck       = `SELECT tenant_id, ` + checkCols + ` FROM server_deployment.application_health_checks WHERE tenant_id = $1 AND id = $2`
	PlatformReadScope = `SET LOCAL ROLE svc_platform_worker; SELECT set_config('app.statement_scope', 'platform', true)`
	SelectAllChecks   = `SELECT tenant_id, ` + checkCols + ` FROM server_deployment.application_health_checks WHERE tenant_id || '/' || id > $1 ORDER BY tenant_id || '/' || id LIMIT $2`
)
