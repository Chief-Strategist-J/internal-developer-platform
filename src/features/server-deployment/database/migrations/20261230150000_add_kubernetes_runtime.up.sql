-- migration:      20261230150000
-- description:    kubernetes servers, release runtime and image releases without a commit
-- author:         platform-core
-- date:           2026-12-30T15:00:00Z
-- reversible:     YES
-- lock_impact:    MEDIUM
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         ADD COLUMN | ALTER TYPE

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE server_deployment.servers ADD COLUMN IF NOT EXISTS kubernetes BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE server_deployment.releases
    ADD COLUMN IF NOT EXISTS runtime VARCHAR(16) NOT NULL DEFAULT 'docker',
    ADD COLUMN IF NOT EXISTS image_ref VARCHAR(255) NOT NULL DEFAULT '';

-- A release of a ready image has no commit; CHAR would pad the empty value with spaces.
ALTER TABLE server_deployment.releases ALTER COLUMN commit_sha TYPE VARCHAR(40);
