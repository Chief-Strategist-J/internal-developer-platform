-- migration:      20261228130200
-- description:    revert: index the pending deployment approvals list
-- author:         platform-core
-- date:           2026-12-28T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX CONCURRENTLY IF EXISTS deployment_orchestrator.idx_app_deployments_awaiting_approval;
