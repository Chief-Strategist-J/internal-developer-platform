-- migration:      20261224151800
-- description:    index the foreign key fk_workload_provisions_strategy
-- author:         platform-core
-- date:           2026-12-24T15:18:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_fk_workload_provisions_strategy_fk ON kubernetes_workload_provisioning.workload_provisions (strategy);
