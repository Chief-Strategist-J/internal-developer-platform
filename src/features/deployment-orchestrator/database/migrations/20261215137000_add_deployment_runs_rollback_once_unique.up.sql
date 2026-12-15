-- migration:      20261215137000
-- description:    one live rollback per source run: unique partial index on (tenant_id, rolled_back_from_run_id) excluding FAILED and BLOCKED rollbacks
-- author:         platform-core
-- date:           2026-12-15T13:45:00Z
-- reversible:     YES
-- lock_impact:    MEDIUM (unique index built non-concurrently; blocks writes to deployment_runs while it builds)
-- replica_impact: NONE (small partial index)
-- compatibility:  BACKWARD_COMPATIBLE (n_minus_1 safe; old writers never set rolled_back_from_run_id)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 120s
-- recipe:         INDEX

SET lock_timeout = '3s';
SET statement_timeout = '120s';

CREATE UNIQUE INDEX IF NOT EXISTS do_runs_rollback_once_uq
    ON deployment_orchestrator.deployment_runs (tenant_id, rolled_back_from_run_id)
    WHERE rolled_back_from_run_id IS NOT NULL AND status NOT IN ('FAILED', 'BLOCKED');
