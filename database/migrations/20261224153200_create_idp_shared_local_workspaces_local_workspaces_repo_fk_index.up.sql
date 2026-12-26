-- migration:      20261224153200
-- description:    index the foreign key local_workspaces_repo_fk
-- author:         platform-core
-- date:           2026-12-24T15:32:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_local_workspaces_repo_fk ON source_control_integration.local_workspaces (tenant_id, repository_id);
