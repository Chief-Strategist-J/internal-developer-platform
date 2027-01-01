-- migration:      20270101130000
-- reversible:     YES

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE server_deployment.servers
    DROP COLUMN IF EXISTS discover_on_trust,
    DROP COLUMN IF EXISTS set_up_on_trust;
ALTER TABLE server_deployment.server_logs DROP COLUMN IF EXISTS stderr;
