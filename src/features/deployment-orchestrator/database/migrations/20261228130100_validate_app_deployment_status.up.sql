-- migration:      20261228130100
-- description:    validate the application deployment status check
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

ALTER TABLE deployment_orchestrator.application_deployments VALIDATE CONSTRAINT do_app_deployments_status_ck;
