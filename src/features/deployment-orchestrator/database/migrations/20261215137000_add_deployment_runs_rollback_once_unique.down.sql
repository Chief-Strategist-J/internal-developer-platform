-- migration:      20261215137000
-- description:    drop the one-live-rollback-per-source-run unique index
-- author:         platform-core
-- date:           2026-12-15T13:45:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX IF EXISTS deployment_orchestrator.do_runs_rollback_once_uq;
