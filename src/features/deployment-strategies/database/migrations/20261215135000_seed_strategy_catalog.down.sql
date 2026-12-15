-- migration:      20261215135000
-- description:    remove the standard strategy catalog rows
-- author:         platform-core
-- date:           2026-12-15T13:50:00Z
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

DELETE FROM deployment_strategies.strategy_catalog WHERE key IN ('rolling', 'canary', 'blue-green', 'progressive-mesh');
