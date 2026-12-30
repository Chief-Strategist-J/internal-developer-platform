-- migration:      20261230150000
-- description:    drop kubernetes runtime and image reference columns
-- author:         platform-core
-- date:           2026-12-30T15:00:00Z
-- reversible:     YES
-- lock_impact:    MEDIUM
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         DROP COLUMN | ALTER TYPE

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE server_deployment.releases ALTER COLUMN commit_sha TYPE CHAR(40);
ALTER TABLE server_deployment.releases DROP COLUMN IF EXISTS runtime, DROP COLUMN IF EXISTS image_ref;
ALTER TABLE server_deployment.servers DROP COLUMN IF EXISTS kubernetes;
