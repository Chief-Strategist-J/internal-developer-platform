-- migration:      20270101170000
-- description:    revert: create change approval decision records and their voters
-- author:         platform-core
-- date:           2027-01-01T17:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS deployment_orchestrator.decision_voters;
DROP TABLE IF EXISTS deployment_orchestrator.decision_records;
DROP FUNCTION IF EXISTS deployment_orchestrator.guard_decision_voter();
DROP FUNCTION IF EXISTS deployment_orchestrator.guard_decision_record();
