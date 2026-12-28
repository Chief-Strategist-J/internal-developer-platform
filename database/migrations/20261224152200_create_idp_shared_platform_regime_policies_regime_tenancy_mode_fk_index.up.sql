-- migration:      20261224152200
-- description:    index the foreign key fk_regime_tenancy_mode
-- author:         platform-core
-- date:           2026-12-24T15:22:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10min
-- recipe:         CREATE INDEX CONCURRENTLY

SET lock_timeout = '3s';
SET statement_timeout = '10min';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_fk_regime_tenancy_mode_fk ON platform_regime.platform_regime_policies (tenant_isolation_mode);
