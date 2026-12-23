-- migration:      20261223090100
-- description:    drop policies.applies_to_providers, applies_to_tiers and rule so the API stores them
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

ALTER TABLE IF EXISTS policy_as_code.policies
    DROP COLUMN IF EXISTS applies_to_providers,
    DROP COLUMN IF EXISTS applies_to_tiers,
    DROP COLUMN IF EXISTS rule;
