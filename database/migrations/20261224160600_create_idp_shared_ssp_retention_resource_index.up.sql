-- migration:      20261224160600
-- description:    index for the ssp retention resource query
-- author:         platform-core
-- date:           2026-12-24T16:06:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ssp_retention_resource ON self_service_provisioning.retention_decisions (tenant_id, resource_id);
