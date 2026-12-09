-- migration:      20261209140100
-- description:    at most one non-terminal rollback per tenant+rollout (R2)
-- author:         platform-core
-- date:           2026-12-09T14:01:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- rows_affected:  0 (index only; legacy duplicates created before the cutoff are exempt and kept)
-- reason:         two POST /rollbacks with different Idempotency-Keys both succeeded for one rollout
-- entity:         automated_rollback
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         INDEX

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE UNIQUE INDEX IF NOT EXISTS rb_events_active_rollout_uq
    ON automated_rollback.rollback_events (tenant_id, rollout_id)
    WHERE status NOT IN ('ROLLED_BACK', 'FAILED')
      AND created_at >= TIMESTAMPTZ '2026-12-09 14:15:00+00';
