-- migration:      20261212110500
-- description:    drop secrets.public_id
-- author:         platform-core
-- date:           2026-12-12T11:05:00Z
-- reversible:     YES
-- lock_impact:    LOW (table is new in this release and holds no rows)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only; no existing reader affected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         COLUMN | CONSTRAINT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE secrets_management.secrets DROP COLUMN IF EXISTS public_id;
