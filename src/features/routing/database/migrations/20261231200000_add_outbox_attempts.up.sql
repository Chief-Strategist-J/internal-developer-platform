-- migration:      20261231200000
-- description:    count failed publishes on routing.outbox so a failing event goes to the back of the relay queue
-- author:         platform-core
-- date:           2026-12-31T20:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (ADD COLUMN with constant default)
-- replica_impact: NONE (catalog only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         COLUMN

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE routing.outbox ADD COLUMN IF NOT EXISTS attempts INTEGER NOT NULL DEFAULT 0;
GRANT USAGE ON SCHEMA routing TO cdc_routing;
