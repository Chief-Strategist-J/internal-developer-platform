SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TRIGGER IF EXISTS trg_incident_outbox_immutable ON incident_management.outbox;
DROP FUNCTION IF EXISTS incident_management.outbox_guard_immutable();
DROP TABLE IF EXISTS incident_management.outbox;
