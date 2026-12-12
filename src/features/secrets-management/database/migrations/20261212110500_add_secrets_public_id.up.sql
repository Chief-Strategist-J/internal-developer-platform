-- migration:      20261212110500
-- description:    add secrets.public_id, the only identifier exposed on the wire (DC-20, AP-05)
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

ALTER TABLE secrets_management.secrets ADD COLUMN IF NOT EXISTS public_id VARCHAR(128) NOT NULL;
ALTER TABLE secrets_management.secrets DROP CONSTRAINT IF EXISTS secrets_public_id_ck;
ALTER TABLE secrets_management.secrets ADD CONSTRAINT secrets_public_id_ck CHECK (public_id <> '' AND public_id = btrim(public_id));
ALTER TABLE secrets_management.secrets DROP CONSTRAINT IF EXISTS secrets_public_id_uk;
ALTER TABLE secrets_management.secrets ADD CONSTRAINT secrets_public_id_uk UNIQUE (public_id);
