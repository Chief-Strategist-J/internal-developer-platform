-- migration:      20261211130000
-- description:    drop step_results.reason
-- author:         platform-core
-- date:           2026-12-11T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_orchestrator.step_results DROP COLUMN IF EXISTS reason;
