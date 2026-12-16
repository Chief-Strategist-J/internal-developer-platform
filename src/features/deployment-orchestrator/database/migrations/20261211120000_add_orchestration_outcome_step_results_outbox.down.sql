-- migration:      20261211120000
-- description:    drop step_results, process_outcome, and outbox tables
-- author:         platform-core
-- date:           2026-12-11T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS deployment_orchestrator.outbox;
DROP TABLE IF EXISTS deployment_orchestrator.process_outcome;
DROP TABLE IF EXISTS deployment_orchestrator.step_results;
