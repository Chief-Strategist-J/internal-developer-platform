-- migration:      20261226130100
-- description:    drop the executor lease column
-- author:         platform-core
-- date:           2026-12-26T13:01:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_orchestrator.application_deployments DROP COLUMN IF EXISTS executor_lease_until;
