SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TRIGGER IF EXISTS trg_cost_allocation_outbox_immutable ON cost_allocation.outbox;
DROP FUNCTION IF EXISTS cost_allocation.outbox_guard_immutable();
DROP TABLE IF EXISTS cost_allocation.outbox;
