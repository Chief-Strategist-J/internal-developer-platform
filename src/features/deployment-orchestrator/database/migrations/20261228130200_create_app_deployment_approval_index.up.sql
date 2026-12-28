-- migration:      20261228130200
-- description:    index the pending deployment approvals list
-- author:         platform-core
-- date:           2026-12-28T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         CREATE INDEX CONCURRENTLY

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_app_deployments_awaiting_approval ON deployment_orchestrator.application_deployments (tenant_id, id) WHERE status = 'AWAITING_APPROVAL';
