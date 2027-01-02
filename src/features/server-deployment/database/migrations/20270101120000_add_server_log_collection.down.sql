-- migration:      20270101120000
-- reversible:     YES

SET lock_timeout = '3s';
SET statement_timeout = '10s';

REVOKE SELECT (tenant_id, id) ON server_deployment.servers FROM svc_platform_worker;
DROP POLICY IF EXISTS servers_platform_read ON server_deployment.servers;
DROP TABLE IF EXISTS server_deployment.server_logs;
ALTER TABLE server_deployment.servers DROP COLUMN IF EXISTS collect_logs;
