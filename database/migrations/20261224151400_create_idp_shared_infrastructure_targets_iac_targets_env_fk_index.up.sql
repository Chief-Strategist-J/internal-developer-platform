-- migration:      20261224151400
-- description:    index the foreign key iac_targets_env_fk
-- author:         platform-core
-- date:           2026-12-24T15:14:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10min
-- recipe:         CREATE INDEX CONCURRENTLY

SET lock_timeout = '3s';
SET statement_timeout = '10min';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_iac_targets_env_fk ON infrastructure_as_code.infrastructure_targets (tenant_id, environment_id);
