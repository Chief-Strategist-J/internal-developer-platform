-- Declarative per-feature PostgreSQL roles and schema grants (D-01, VII.1)
-- Auto-derived from src/features/*/context.yml persistence declarations.

CREATE SCHEMA IF NOT EXISTS platform;
CREATE SCHEMA IF NOT EXISTS orchestration;

DO $$
DECLARE
    role_name TEXT;
    role_list TEXT[] := ARRAY[
        'svc_platform',
        'svc_orchestration',
        'svc_outbox_relay',
        'svc_service_catalog',
        'svc_rbac',
        'svc_gitops_reconciliation',
        'svc_workload_provisioning',
        'svc_policy_as_code',
        'svc_platform_regime',
        'svc_disaster_recovery',
        'svc_cost_allocation',
        'svc_image_security',
        'svc_environment_management',
        'svc_identity_integration',
        'svc_automated_rollback',
        'svc_deployment_orchestrator',
        'svc_slo_management',
        'svc_platform_audit_trail',
        'svc_platform_audit_trail_relay',
        'svc_incident_management',
        'svc_incident_management_worker'
    ];
BEGIN
    FOREACH role_name IN ARRAY role_list LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = role_name) THEN
            EXECUTE format('CREATE ROLE %I NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE', role_name);
        END IF;
    END LOOP;
END $$;

REVOKE ALL ON SCHEMA platform FROM PUBLIC;
GRANT USAGE, CREATE ON SCHEMA platform TO svc_platform;
REVOKE ALL ON SCHEMA orchestration FROM PUBLIC;
GRANT USAGE, CREATE ON SCHEMA orchestration TO svc_orchestration;

-- Non-bypass application login role: RLS applies (NOSUPERUSER NOBYPASSRLS); features reach their schema via SET LOCAL ROLE svc_*.
-- The password is provisioned out-of-band (ALTER ROLE idp_app PASSWORD ...) and injected through the DATABASE_URL secret; never committed.
DO $$
DECLARE
    role_name TEXT;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_app') THEN
        CREATE ROLE idp_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOINHERIT;
    END IF;
    FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname LIKE 'svc\_%' LOOP
        EXECUTE format('GRANT %I TO idp_app', role_name);
    END LOOP;
END $$;
