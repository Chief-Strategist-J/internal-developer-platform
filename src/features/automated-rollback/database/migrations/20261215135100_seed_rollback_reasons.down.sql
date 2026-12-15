-- migration:      20261215135100
-- description:    remove the standard rollback reason rows
-- author:         platform-core
-- date:           2026-12-15T13:51:00Z
-- reversible:     YES
-- lock_impact:    NONE
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         REFERENCE-SEED

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DELETE FROM automated_rollback.rollback_reasons WHERE code IN ('error_rate_high', 'latency_high', 'pods_crashing', 'wrong_behaviour', 'security_issue');
