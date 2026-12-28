-- migration:      20261224151200
-- description:    index the foreign key iac_env_conn_fk
-- author:         platform-core
-- date:           2026-12-24T15:12:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_iac_env_conn_fk ON infrastructure_as_code.infrastructure_environments (tenant_id, connection_id);
