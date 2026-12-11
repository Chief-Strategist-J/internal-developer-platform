-- migration:      20261211140000
-- description:    drop step_leases
-- author:         platform-core
-- date:           2026-12-11T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS deployment_orchestrator.step_leases;
