-- migration:      20261212100000
-- description:    create platform_audit_trail schema and append-only guard function
-- author:         platform-core
-- date:           2026-12-12T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE SCHEMA and CREATE FUNCTION only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only; no existing reader affected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         SCHEMA | FUNCTION | ROLE | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE SCHEMA IF NOT EXISTS platform_audit_trail;
REVOKE ALL ON SCHEMA platform_audit_trail FROM PUBLIC;

CREATE OR REPLACE FUNCTION platform_audit_trail.audit_reject_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    RAISE EXCEPTION 'platform_audit_trail: % on % is rejected, audit records are append-only', TG_OP, TG_TABLE_NAME
        USING ERRCODE = 'P0001';
END
$fn$;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_audit_trail') THEN
        CREATE ROLE svc_platform_audit_trail NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_audit_trail_relay') THEN
        CREATE ROLE svc_platform_audit_trail_relay NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_app') THEN
        GRANT svc_platform_audit_trail, svc_platform_audit_trail_relay TO idp_app;
    END IF;
END $$;

GRANT USAGE ON SCHEMA platform_audit_trail TO svc_platform_audit_trail, svc_platform_audit_trail_relay;
