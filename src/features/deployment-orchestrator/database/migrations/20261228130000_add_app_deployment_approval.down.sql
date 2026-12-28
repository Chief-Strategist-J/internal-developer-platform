-- migration:      20261228130000
-- description:    revert: add deployment approval states and the approver of an application deployment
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

UPDATE deployment_orchestrator.application_deployments SET status = 'CANCELLED' WHERE status IN ('AWAITING_APPROVAL', 'REJECTED');
ALTER TABLE deployment_orchestrator.application_deployments DROP CONSTRAINT IF EXISTS do_app_deployments_status_ck;
ALTER TABLE deployment_orchestrator.application_deployments ADD CONSTRAINT do_app_deployments_status_ck CHECK (status IN ('PENDING', 'VALIDATING', 'PULLING_IMAGE', 'STARTING', 'HEALTH_CHECKING', 'SUCCEEDED', 'FAILED', 'CANCELLING', 'CANCELLED', 'ROLLING_BACK', 'ROLLED_BACK')) NOT VALID;
ALTER TABLE deployment_orchestrator.application_deployments DROP COLUMN IF EXISTS approval_decided_by;
ALTER TABLE deployment_orchestrator.application_deployments DROP COLUMN IF EXISTS approval_decided_at;
