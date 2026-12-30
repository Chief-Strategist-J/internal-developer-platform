-- migration:      20261230120000
-- description:    drop server setup, certificate, DNS and image release columns
-- author:         platform-core
-- date:           2026-12-30T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | DROP COLUMN

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS server_deployment.setup_runs;
ALTER TABLE server_deployment.releases DROP COLUMN IF EXISTS source, DROP COLUMN IF EXISTS run_id;
ALTER TABLE server_deployment.apps DROP COLUMN IF EXISTS cert_expires_at, DROP COLUMN IF EXISTS cert_error,
    DROP COLUMN IF EXISTS dns_provider, DROP COLUMN IF EXISTS dns_zone, DROP COLUMN IF EXISTS dns_connection,
    DROP COLUMN IF EXISTS dns_type, DROP COLUMN IF EXISTS dns_value;
ALTER TABLE server_deployment.servers DROP COLUMN IF EXISTS web_server, DROP COLUMN IF EXISTS active_web_server;
