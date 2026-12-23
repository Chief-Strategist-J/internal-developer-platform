-- migration:      20261223090100
-- description:    add policies.applies_to_providers, applies_to_tiers and rule so the API stores them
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

ALTER TABLE policy_as_code.policies
    ADD COLUMN IF NOT EXISTS applies_to_providers text[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS applies_to_tiers text[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS rule jsonb;
