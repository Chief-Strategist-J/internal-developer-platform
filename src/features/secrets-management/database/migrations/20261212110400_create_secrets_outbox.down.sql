-- migration:      20261212110400
-- description:    drop secrets_outbox
-- author:         platform-core
-- date:           2026-12-12T11:04:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- data_loss:      YES (unpublished audit events are lost)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP FUNCTION IF EXISTS secrets_management.secrets_outbox_prune(INTERVAL);
DROP FUNCTION IF EXISTS secrets_management.secrets_outbox_guard_delete();
DROP TABLE IF EXISTS secrets_management.secrets_outbox;
DROP FUNCTION IF EXISTS secrets_management.secrets_outbox_guard_update();
