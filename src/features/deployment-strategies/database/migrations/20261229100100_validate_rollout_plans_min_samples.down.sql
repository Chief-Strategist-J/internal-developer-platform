-- migration:      20261229100100
-- description:    no-op; a validated CHECK has no un-validated form
-- author:         platform-core
-- date:           2026-12-29T10:01:00Z
-- reversible:     YES
-- lock_impact:    NONE
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

SELECT 1;
