-- migration:      20261208120000
-- description:    drop automated_rollback schema and relations

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP POLICY IF EXISTS rb_freezes_tenant_isolation ON automated_rollback.service_freezes;
DROP POLICY IF EXISTS rb_events_tenant_isolation ON automated_rollback.rollback_events;
DROP TRIGGER IF EXISTS trg_rb_freezes_immutable ON automated_rollback.service_freezes;
DROP TRIGGER IF EXISTS trg_rb_events_immutable ON automated_rollback.rollback_events;
DROP FUNCTION IF EXISTS automated_rollback.forbid_immutable_columns();
DROP TABLE IF EXISTS automated_rollback.processed_events;
DROP TABLE IF EXISTS automated_rollback.outbox;
DROP TABLE IF EXISTS automated_rollback.service_freezes;
DROP TABLE IF EXISTS automated_rollback.rollback_events;
DROP TABLE IF EXISTS automated_rollback.tenant_ref;
DROP SCHEMA IF EXISTS automated_rollback;
