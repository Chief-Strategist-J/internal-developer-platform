-- migration:      20261212110000
-- description:    drop secrets_management schema and guard function
-- author:         platform-core
-- date:           2026-12-12T11:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- data_loss:      NONE (schema is empty once later migrations are reverted)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP FUNCTION IF EXISTS secrets_management.reject_mutation();
DROP SCHEMA IF EXISTS secrets_management;
