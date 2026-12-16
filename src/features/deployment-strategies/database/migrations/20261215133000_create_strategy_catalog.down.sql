-- migration:      20261215133000
-- description:    drop deployment_strategies.strategy_catalog
-- author:         platform-core
-- date:           2026-12-15T13:30:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS deployment_strategies.strategy_catalog;
