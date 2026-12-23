-- migration:      20261217140000
-- description:    widen operation_ledger.state so the allowed value pending_confirmation (20 characters) can be stored
-- author:         platform-core
-- date:           2026-12-17T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (varchar widening is a catalog-only change)
-- replica_impact: NONE (no table rewrite)
-- compatibility:  BACKWARD_COMPATIBLE (n_minus_1 safe)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | FORCE RLS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE source_control_integration.operation_ledger ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.operation_ledger FORCE ROW LEVEL SECURITY;

ALTER TABLE source_control_integration.operation_ledger ALTER COLUMN state TYPE varchar(32);
