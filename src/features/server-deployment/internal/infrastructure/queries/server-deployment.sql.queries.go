/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT SQL (V.3 role 12)

 1. Role:
    - All statements of the feature; every one is tenant predicated and runs under row level security.
*/
package queries

const serverCols = `tenant_id, id, name, host, port, username, host_key, fingerprint, trusted, created_at`

const (
	SelectServers = `SELECT ` + serverCols + ` FROM server_deployment.servers WHERE tenant_id = $1 ORDER BY name LIMIT $2`
	SelectServer  = `SELECT ` + serverCols + ` FROM server_deployment.servers WHERE tenant_id = $1 AND id = $2`
	InsertServer  = `INSERT INTO server_deployment.servers (` + serverCols + `) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`
	TrustServer   = `UPDATE server_deployment.servers SET trusted = true WHERE tenant_id = $1 AND id = $2`
	DeleteServer  = `DELETE FROM server_deployment.servers WHERE tenant_id = $1 AND id = $2`
)

const appSelect = `SELECT a.tenant_id, a.id, a.server_id, a.name, a.repository_id, a.dockerfile, a.container_port, a.hostname, a.created_at,
	COALESCE((SELECT status FROM server_deployment.releases r WHERE r.tenant_id = a.tenant_id AND r.app_id = a.id ORDER BY created_at DESC, id DESC LIMIT 1), ''),
	COALESCE((SELECT commit_sha FROM server_deployment.releases r WHERE r.tenant_id = a.tenant_id AND r.app_id = a.id AND r.status = 'LIVE'), '')
	FROM server_deployment.apps a WHERE a.tenant_id = $1`

const releaseCols = `tenant_id, id, app_id, commit_sha, image, reuse_image, host_port, status, failure, created_at`

const (
	SelectApps = appSelect + ` ORDER BY a.name LIMIT $2`
	SelectApp  = appSelect + ` AND a.id = $2`
	InsertApp  = `INSERT INTO server_deployment.apps (tenant_id, id, server_id, name, repository_id, dockerfile, container_port, hostname, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`
	DeleteApp  = `DELETE FROM server_deployment.apps WHERE tenant_id = $1 AND id = $2
		AND NOT EXISTS (SELECT 1 FROM server_deployment.releases r WHERE r.tenant_id = $1 AND r.app_id = $2 AND r.status = 'DEPLOYING')`

	SelectReleases = `SELECT ` + releaseCols + `, '' FROM server_deployment.releases WHERE tenant_id = $1 AND app_id = $2 ORDER BY created_at DESC, id DESC LIMIT $3`
	SelectRelease  = `SELECT ` + releaseCols + `, log FROM server_deployment.releases WHERE tenant_id = $1 AND id = $2`
	InsertRelease  = `INSERT INTO server_deployment.releases (` + releaseCols + `) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`
	AppendLog      = `UPDATE server_deployment.releases SET log = right(log || $3, $4) WHERE tenant_id = $1 AND id = $2`
	SupersedeLive  = `UPDATE server_deployment.releases SET status = 'SUPERSEDED' WHERE tenant_id = $1 AND app_id = $2 AND status = 'LIVE'`
	PromoteRelease = `UPDATE server_deployment.releases SET status = 'LIVE', host_port = $3, finished_at = now() WHERE tenant_id = $1 AND id = $2 AND status = 'DEPLOYING'`
	FailRelease    = `UPDATE server_deployment.releases SET status = 'FAILED', failure = $3, finished_at = now() WHERE tenant_id = $1 AND id = $2 AND status = 'DEPLOYING'`
	ExpireStale    = `UPDATE server_deployment.releases SET status = 'FAILED', failure = 'deployment was interrupted or timed out', finished_at = now()
		WHERE tenant_id = $1 AND status = 'DEPLOYING' AND created_at < now() - make_interval(secs => $2)`

	InsertOutbox = `INSERT INTO server_deployment.outbox_events (tenant_id, id, aggregate_type, aggregate_id, event_type, payload_json) VALUES ($1,$2,$3,$4,$5,$6)`

	RelayReadScope   = `SET LOCAL ROLE cdc_server_deployment`
	RelayResetScope  = `RESET ROLE`
	RelayTenantScope = `SELECT set_config('role', 'svc_server_deployment', true), set_config('app.current_tenant_id', $1, true)`
	RelaySelect      = `SELECT id, tenant_id, event_type, aggregate_type || '/' || aggregate_id, payload_json::text, occurred_at
		FROM server_deployment.outbox_events WHERE published_at IS NULL ORDER BY attempts, occurred_at, id LIMIT $1`
	RelayMark = `UPDATE server_deployment.outbox_events SET published_at = now() WHERE tenant_id = $1 AND id = $2`
	RelayFail = `UPDATE server_deployment.outbox_events SET attempts = attempts + 1 WHERE tenant_id = $1 AND id = $2`
)
