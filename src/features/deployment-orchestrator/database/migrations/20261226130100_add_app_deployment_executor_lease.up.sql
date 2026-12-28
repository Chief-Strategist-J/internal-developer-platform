-- migration:      20261226130100
-- description:    add the executor lease column so one replica advances a deployment at a time
-- author:         platform-core
-- date:           2026-12-26T13:01:00Z
-- reversible:     YES
-- lock_impact:    LOW (nullable column, no rewrite)
-- replica_impact: NONE
-- compatibility:  n_minus_1
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         EXPAND

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_orchestrator.application_deployments ADD COLUMN IF NOT EXISTS executor_lease_until TIMESTAMPTZ NULL;
