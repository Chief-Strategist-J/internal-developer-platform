-- migration:      20261201180000
-- description:    drop deployment_orchestrator schema
-- author:         platform-core
-- date:           2026-12-01T18:00:00Z
-- reversible:     YES
-- lock_risk:      LOW

SET lock_timeout = '3s';
DROP SCHEMA IF EXISTS deployment_orchestrator CASCADE;
