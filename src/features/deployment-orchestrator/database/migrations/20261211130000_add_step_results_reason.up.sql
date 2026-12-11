-- migration:      20261211130000
-- description:    persist step failure reason on step_results for idempotent replay
-- author:         platform-core
-- date:           2026-12-11T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (ADD COLUMN with constant default; metadata-only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (additive column with default)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         ADD_COLUMN

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_orchestrator.step_results
    ADD COLUMN IF NOT EXISTS reason TEXT NOT NULL DEFAULT '';
