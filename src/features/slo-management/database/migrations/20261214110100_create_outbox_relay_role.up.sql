SET lock_timeout = '3s';
SET statement_timeout = '10s';

-- description:    read-only cross-tenant relay role for slo_management.slo_outbox_events (DC-170)

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cdc_slo_management') THEN
        CREATE ROLE cdc_slo_management NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_app') THEN
        GRANT cdc_slo_management TO idp_app;
    END IF;
END
$$;

GRANT USAGE ON SCHEMA slo_management TO cdc_slo_management;

SELECT idp_shared.apply_outbox_relay_policy('slo_management.slo_outbox_events', 'cdc_slo_management');
