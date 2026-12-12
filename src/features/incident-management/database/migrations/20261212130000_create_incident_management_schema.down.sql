-- migration:      20261212130000
-- description:    drop incident_management schema
-- author:         platform-core
-- date:           2026-12-12T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- data_loss:      YES (incidents, timeline and unprocessed webhooks are lost)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS incident_management.incident_timeline;
DROP TABLE IF EXISTS incident_management.incidents;
DROP TABLE IF EXISTS incident_management.webhook_inbox;
DROP FUNCTION IF EXISTS incident_management.incidents_guard_update();
DROP SCHEMA IF EXISTS incident_management;
