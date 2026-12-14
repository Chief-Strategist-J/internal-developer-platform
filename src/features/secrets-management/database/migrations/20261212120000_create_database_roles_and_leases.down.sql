-- migration:      20261212120000
-- description:    drop database_roles and leases; refuses while any ephemeral account may still exist
-- author:         platform-core
-- date:           2026-12-12T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- data_loss:      YES (database role definitions and revoked lease history)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM secrets_management.leases WHERE state <> 'revoked') THEN
        RAISE EXCEPTION 'secrets_management: revoke every lease before dropping the lease tables';
    END IF;
END $$;

DROP TABLE IF EXISTS secrets_management.leases;
DROP FUNCTION IF EXISTS secrets_management.leases_guard_update();
DROP TABLE IF EXISTS secrets_management.database_roles;
