-- migration:      20261212110200
-- description:    drop secrets and secret_versions
-- author:         platform-core
-- date:           2026-12-12T11:02:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- data_loss:      YES (all stored envelope ciphertext is destroyed; restore from backup only)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS secrets_management.secret_versions;
DROP TABLE IF EXISTS secrets_management.secrets;
DROP FUNCTION IF EXISTS secrets_management.secret_versions_immutable();
DROP FUNCTION IF EXISTS secrets_management.secrets_guard_update();
