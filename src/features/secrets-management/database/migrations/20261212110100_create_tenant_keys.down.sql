-- migration:      20261212110100
-- description:    drop tenant_keys
-- author:         platform-core
-- date:           2026-12-12T11:01:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- data_loss:      YES (key references are dropped; ciphertext becomes undecryptable by the platform until restored)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS secrets_management.tenant_keys;
