-- migration:      20261224150500
-- description:    index the foreign key ds_exec_plan_fk
-- author:         platform-core
-- date:           2026-12-24T15:05:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ds_exec_plan_fk ON deployment_strategies.rollout_executions (plan_id);
