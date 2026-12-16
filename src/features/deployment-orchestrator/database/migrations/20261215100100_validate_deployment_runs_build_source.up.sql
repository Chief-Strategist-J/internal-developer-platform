-- migration:      20261215100100
-- description:    validate the NOT VALID build_mode and build_duration_ms checks added by 20261215100000 (DC-118)
-- author:         platform-core
-- date:           2026-12-15T10:01:00Z
-- reversible:     YES
-- lock_impact:    LOW (VALIDATE CONSTRAINT takes SHARE UPDATE EXCLUSIVE and does not block writes)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE (constraints already enforced on new writes)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 5min
-- recipe:         CHECK

SET lock_timeout = '3s';
SET statement_timeout = '5min';

ALTER TABLE deployment_orchestrator.deployment_runs VALIDATE CONSTRAINT do_runs_build_mode_ck;
ALTER TABLE deployment_orchestrator.deployment_runs VALIDATE CONSTRAINT do_runs_build_duration_ck;
