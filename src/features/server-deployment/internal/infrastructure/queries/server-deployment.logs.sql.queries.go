package queries

const (
	SelectLogServers = `SELECT tenant_id, id FROM server_deployment.servers WHERE tenant_id || '/' || id > $1 ORDER BY tenant_id || '/' || id LIMIT $2`
	SelectLastLogs   = `SELECT source, stderr, max(logged_at) FROM server_deployment.server_logs WHERE tenant_id = $1 AND server_id = $2 GROUP BY source, stderr`
	InsertLog        = `INSERT INTO server_deployment.server_logs (tenant_id, server_id, source, logged_at, line, stderr) VALUES ($1,$2,$3,$4,$5,$6)`
	PurgeLogs        = `DELETE FROM server_deployment.server_logs WHERE tenant_id = $1 AND server_id = $2 AND logged_at < $3`
	SelectLogs       = `SELECT id, source, logged_at, line FROM server_deployment.server_logs
WHERE tenant_id = $1 AND server_id = $2 AND logged_at >= $3 AND ($4 = '' OR source = $4) AND ($5 = '' OR strpos(lower(line), lower($5)) > 0)
AND ($6 = 0 OR (logged_at, id) < (SELECT logged_at, id FROM server_deployment.server_logs WHERE tenant_id = $1 AND server_id = $2 AND id = $6))
ORDER BY logged_at DESC, id DESC LIMIT $7`
)

const (
	SelectLogHours = `SELECT source, date_trunc('hour', logged_at, 'UTC') AS hour, count(*), count(*) FILTER (WHERE line ~* $4) FROM server_deployment.server_logs
WHERE tenant_id = $1 AND server_id = $2 AND logged_at >= $3 GROUP BY source, hour ORDER BY source, hour`
	SelectLogErrors = `SELECT source, regexp_replace(line, '(0x)?[0-9a-fA-F]*[0-9][0-9a-fA-F]*', '#', 'g') AS pattern, count(*), min(logged_at), max(logged_at), count(*) OVER ()
FROM server_deployment.server_logs WHERE tenant_id = $1 AND server_id = $2 AND logged_at >= $3 AND line ~* $4
GROUP BY source, pattern ORDER BY count(*) DESC, max(logged_at) DESC LIMIT $5`
)
