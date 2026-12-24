SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS platform_regime.idx_fk_regime_tenancy_mode_fk;
