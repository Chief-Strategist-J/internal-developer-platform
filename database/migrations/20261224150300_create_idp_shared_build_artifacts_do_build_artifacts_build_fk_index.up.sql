-- migration:      20261224150300
-- description:    index the foreign key do_build_artifacts_build_fk
-- author:         platform-core
-- date:           2026-12-24T15:03:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_do_build_artifacts_build_fk ON deployment_orchestrator.build_artifacts (tenant_id, build_id);
