-- migration:      20261212110300
-- description:    drop secret_bindings
-- author:         platform-core
-- date:           2026-12-12T11:03:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- data_loss:      YES (binding rows are dropped; workloads lose access until re-bound)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS secrets_management.secret_bindings;
