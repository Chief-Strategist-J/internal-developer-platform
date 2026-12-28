-- migration:      20261224152700
-- description:    index the foreign key rbac_role_hierarchy_child_role_fk
-- author:         platform-core
-- date:           2026-12-24T15:27:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_rbac_role_hierarchy_child_role_fk ON role_based_access_control.rbac_role_hierarchy (child_role);
