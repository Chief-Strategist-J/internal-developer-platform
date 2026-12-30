-- migration:      20261230140000
-- description:    restore the three web server choice
-- author:         platform-core
-- date:           2026-12-30T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         DROP COLUMN | CHECK

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE server_deployment.setup_runs DROP COLUMN IF EXISTS install_kubernetes;

-- Not validated: servers that already chose a newer web server keep their row.
ALTER TABLE server_deployment.servers DROP CONSTRAINT IF EXISTS servers_web_server_ck;
ALTER TABLE server_deployment.servers ADD CONSTRAINT servers_web_server_ck CHECK (web_server IN ('nginx', 'apache', 'traefik')) NOT VALID;

ALTER TABLE server_deployment.servers DROP CONSTRAINT IF EXISTS servers_active_web_server_ck;
ALTER TABLE server_deployment.servers ADD CONSTRAINT servers_active_web_server_ck CHECK (active_web_server IN ('nginx', 'apache', 'traefik')) NOT VALID;

