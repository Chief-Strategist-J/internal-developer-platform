-- migration:      20261215131100
-- description:    validate the NOT VALID deploy run link check added by 20261215131000 (DC-118)
-- author:         platform-core
-- date:           2026-12-15T13:11:00Z
-- reversible:     YES
-- lock_impact:    LOW (VALIDATE CONSTRAINT takes SHARE UPDATE EXCLUSIVE and does not block writes)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 5min
-- recipe:         CHECK

SET lock_timeout = '3s';
SET statement_timeout = '5min';

ALTER TABLE deployment_strategies.rollout_executions VALIDATE CONSTRAINT ds_exec_deploy_run_fmt_ck;
