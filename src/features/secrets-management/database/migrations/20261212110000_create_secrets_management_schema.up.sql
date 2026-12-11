-- migration:      20261212110000
-- description:    create secrets_management schema, roles and mutation-rejecting guard function
-- author:         platform-core
-- date:           2026-12-12T11:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE for a new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only; no existing reader affected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         SCHEMA | FUNCTION | ROLE | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE SCHEMA IF NOT EXISTS secrets_management;
REVOKE ALL ON SCHEMA secrets_management FROM PUBLIC;

CREATE OR REPLACE FUNCTION secrets_management.reject_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    RAISE EXCEPTION 'secrets_management: % on % is rejected', TG_OP, TG_TABLE_NAME
        USING ERRCODE = 'P0001';
END
$fn$;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_secrets_management') THEN
        CREATE ROLE svc_secrets_management NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_secrets_management_relay') THEN
        CREATE ROLE svc_secrets_management_relay NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_app') THEN
        GRANT svc_secrets_management, svc_secrets_management_relay TO idp_app;
    END IF;
END $$;

GRANT USAGE ON SCHEMA secrets_management TO svc_secrets_management, svc_secrets_management_relay;
