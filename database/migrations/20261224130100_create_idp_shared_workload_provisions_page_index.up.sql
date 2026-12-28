-- migration:      20261224130100
-- description:    index the paged workload_provisions list
-- author:         platform-core
-- date:           2026-12-24T13:01:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_workload_provisions_page ON kubernetes_workload_provisioning.workload_provisions (tenant_id, created_at DESC, id DESC);
