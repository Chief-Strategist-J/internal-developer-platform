-- migration:      20261217150000
-- description:    drop deployment_orchestrator.build_settings
-- author:         platform-core
-- date:           2026-12-17T15:00:00Z
-- reversible:     YES
-- lock_impact:    NONE
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS deployment_orchestrator.build_settings;
