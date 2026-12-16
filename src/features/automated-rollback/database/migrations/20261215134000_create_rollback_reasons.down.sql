-- migration:      20261215134000
-- description:    drop automated_rollback.rollback_reasons
-- author:         platform-core
-- date:           2026-12-15T13:40:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS automated_rollback.rollback_reasons;
