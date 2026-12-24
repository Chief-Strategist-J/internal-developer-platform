-- migration:      20261224130200
-- description:    index the paged dr_plans list
-- author:         platform-core
-- date:           2026-12-24T13:02:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         CREATE INDEX CONCURRENTLY

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_dr_plans_page ON disaster_recovery.dr_plans (tenant_id, created_at DESC, id DESC);
