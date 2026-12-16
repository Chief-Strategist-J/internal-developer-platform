-- migration:      20261215132100
-- description:    validate the NOT VALID strategy and rollback link checks added by 20261215132000 (DC-118)
-- author:         platform-core
-- date:           2026-12-15T13:21:00Z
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

ALTER TABLE deployment_orchestrator.deployment_runs VALIDATE CONSTRAINT do_runs_strategy_id_ck;
ALTER TABLE deployment_orchestrator.deployment_runs VALIDATE CONSTRAINT do_runs_rb_from_fmt_ck;
ALTER TABLE deployment_orchestrator.deployment_runs VALIDATE CONSTRAINT do_runs_rb_reason_len_ck;
