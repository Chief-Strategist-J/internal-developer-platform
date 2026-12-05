-- migration:      20261205150000
-- description:    drop platform.idempotency_record storage ledger
-- author:         platform-core
-- date:           2026-12-05T15:00:00Z
-- reversible:     YES
-- lock_risk:      LOW

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP INDEX IF EXISTS platform.idx_platform_idempotency_state_lease;
DROP INDEX IF EXISTS platform.idx_platform_idempotency_expires_at;
DROP TABLE IF EXISTS platform.idempotency_record;
