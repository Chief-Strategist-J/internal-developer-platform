-- migration:      20261226150290
-- description:    revert: create routing.platform_settings
-- author:         platform-core
-- date:           2026-12-28T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS routing.platform_settings;
