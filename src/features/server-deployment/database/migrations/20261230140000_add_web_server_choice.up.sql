-- migration:      20261230140000
-- description:    none and four more web servers, optional kubernetes on setup runs
-- author:         platform-core
-- date:           2026-12-30T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         ADD COLUMN | CHECK

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE server_deployment.setup_runs ADD COLUMN IF NOT EXISTS install_kubernetes BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE server_deployment.servers DROP CONSTRAINT IF EXISTS servers_web_server_ck;
ALTER TABLE server_deployment.servers ADD CONSTRAINT servers_web_server_ck CHECK (web_server IN ('none', 'apache', 'nginx', 'traefik', 'caddy', 'haproxy', 'envoy', 'lighttpd')) NOT VALID;
ALTER TABLE server_deployment.servers VALIDATE CONSTRAINT servers_web_server_ck;

ALTER TABLE server_deployment.servers DROP CONSTRAINT IF EXISTS servers_active_web_server_ck;
ALTER TABLE server_deployment.servers ADD CONSTRAINT servers_active_web_server_ck CHECK (active_web_server IN ('none', 'apache', 'nginx', 'traefik', 'caddy', 'haproxy', 'envoy', 'lighttpd')) NOT VALID;
ALTER TABLE server_deployment.servers VALIDATE CONSTRAINT servers_active_web_server_ck;

