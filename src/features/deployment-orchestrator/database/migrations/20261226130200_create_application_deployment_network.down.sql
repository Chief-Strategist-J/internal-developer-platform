-- migration:      20261226130200
-- description:    drop the network intent table
-- author:         platform-core
-- date:           2026-12-26T13:02:00Z
-- reversible:     YES
-- lock_impact:    LOW (new table)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS deployment_orchestrator.application_deployment_network;
