-- migration:      20261223090000
-- description:    add identity_group_mappings.created_by so the creator cannot approve their own mapping
-- author:         platform-core
-- date:           2026-12-23T09:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         ADD COLUMN

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE identity_integration.identity_group_mappings
    ADD COLUMN IF NOT EXISTS created_by text NOT NULL DEFAULT '';
