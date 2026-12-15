-- migration:      20261215134100
-- description:    drop automated_rollback.rollback_tenant_reasons
-- author:         platform-core
-- date:           2026-12-15T13:41:00Z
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

DROP TABLE IF EXISTS automated_rollback.rollback_tenant_reasons;
