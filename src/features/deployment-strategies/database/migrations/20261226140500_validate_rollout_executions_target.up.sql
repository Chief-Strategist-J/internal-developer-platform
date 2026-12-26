-- migration:      20261226140500
-- description:    validate network checks on rollout_executions
-- author:         platform-core
-- date:           2026-12-26T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_strategies.rollout_executions VALIDATE CONSTRAINT ds_exec_app_fmt_ck;
ALTER TABLE deployment_strategies.rollout_executions VALIDATE CONSTRAINT ds_exec_environment_ck;
