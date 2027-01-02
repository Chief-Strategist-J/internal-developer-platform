-- Declarative PostgreSQL role model (Data Contract v2.0 DC-170, DC-171, DC-172, DC-74). Idempotent; re-applied on every migrate run.
-- Applied by the migration runner (src/infra/db) as the admin role. Session settings read here (never interpolated):
--   idp.env                  'development' enables the dev gateway login; anything else (or unset) is production-safe
--   idp.gateway_password     optional password for the dev gateway login (set via set_config by the runner)
--   idp.monitor_password     optional password for the idp_monitor metrics login
--   idp.revoke_legacy_app    'on' revokes every svc_* membership from the legacy shared login idp_app (cutover step)
-- Conventions: docs/database/roles-and-tenancy.md

CREATE SCHEMA IF NOT EXISTS platform;
CREATE SCHEMA IF NOT EXISTS orchestration;
CREATE SCHEMA IF NOT EXISTS idp_shared;

REVOKE ALL ON SCHEMA public FROM PUBLIC;
REVOKE ALL ON SCHEMA idp_shared FROM PUBLIC;
GRANT USAGE ON SCHEMA idp_shared TO PUBLIC;

-- Role model per feature. svc_<slug> is the contract's {feature}_app (the login that holds DML through RLS); its LOGIN
-- attribute and password are provisioned out-of-band per environment, never committed. No role created here is a
-- member of another feature's role, owns RLS exemptions, or may create objects outside its migrator.
CREATE OR REPLACE FUNCTION idp_shared.ensure_feature_roles(p_slug text, p_schema text, p_adopt boolean DEFAULT false)
RETURNS void
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_owner    text := p_slug || '_owner';
    v_migrator text := p_slug || '_migrator';
    v_app      text := 'svc_' || p_slug;
    v_reader   text := p_slug || '_reader';
    v_support  text := p_slug || '_support';
    v_cdc      text := 'cdc_' || p_slug;
    v_role     text;
    v_obj      record;
BEGIN
    IF p_slug !~ '^[a-z][a-z0-9_]{1,40}$' OR p_schema !~ '^[a-z][a-z0-9_]{1,62}$' THEN
        RAISE EXCEPTION 'invalid feature slug or schema: % / %', p_slug, p_schema USING ERRCODE = '22023';
    END IF;
    FOREACH v_role IN ARRAY ARRAY[v_owner, v_migrator, v_app, v_reader, v_support, v_cdc] LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = v_role) THEN
            EXECUTE format('CREATE ROLE %I NOLOGIN', v_role);
        END IF;
        EXECUTE format('ALTER ROLE %I NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS', v_role);
        EXECUTE format('ALTER ROLE %I SET search_path = %I, pg_catalog', v_role, p_schema);
    END LOOP;
    FOREACH v_role IN ARRAY ARRAY[v_app, v_reader, v_support, v_cdc] LOOP
        EXECUTE format('ALTER ROLE %I NOINHERIT', v_role);
    END LOOP;
    EXECUTE format('GRANT %I TO %I', v_owner, v_migrator);

    IF NOT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = p_schema) THEN
        EXECUTE format('CREATE SCHEMA %I AUTHORIZATION %I', p_schema, v_owner);
    ELSIF p_adopt THEN
        EXECUTE format('ALTER SCHEMA %I OWNER TO %I', p_schema, v_owner);
        FOR v_obj IN
            SELECT c.oid::regclass::text AS name, CASE c.relkind WHEN 'S' THEN 'SEQUENCE' WHEN 'v' THEN 'VIEW'
                   WHEN 'm' THEN 'MATERIALIZED VIEW' ELSE 'TABLE' END AS kind
            FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = p_schema AND c.relkind IN ('r', 'p', 'v', 'm', 'S')
        LOOP
            EXECUTE format('ALTER %s %s OWNER TO %I', v_obj.kind, v_obj.name, v_owner);
        END LOOP;
    END IF;

    EXECUTE format('REVOKE ALL ON SCHEMA %I FROM PUBLIC', p_schema);
    EXECUTE format('REVOKE CREATE ON SCHEMA %I FROM %I, %I, %I, %I', p_schema, v_app, v_reader, v_support, v_cdc);
    EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I, %I, %I, %I, %I', p_schema, v_app, v_reader, v_support, v_cdc, v_migrator);
    EXECUTE format('GRANT CREATE ON SCHEMA %I TO %I', p_schema, v_migrator);

    EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I, %I IN SCHEMA %I GRANT SELECT ON TABLES TO %I',
                   v_owner, v_migrator, p_schema, v_reader);
    EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I, %I REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC', v_owner, v_migrator);
END;
$$;
REVOKE ALL ON FUNCTION idp_shared.ensure_feature_roles(text, text, boolean) FROM PUBLIC;

-- Features with a dedicated schema. A feature adds its line here (slug, schema); p_adopt moves existing objects to the owner
-- role and is a reviewed one-time step, never the default, because SECURITY DEFINER functions owned by an admin stop
-- bypassing RLS once re-owned.
SELECT idp_shared.ensure_feature_roles('platform_audit_trail', 'platform_audit_trail');
SELECT idp_shared.ensure_feature_roles('secrets_management', 'secrets_management');
SELECT idp_shared.ensure_feature_roles('incident_management', 'incident_management');
SELECT idp_shared.ensure_feature_roles('slo_management', 'slo_management');
SELECT idp_shared.ensure_feature_roles('source_control_integration', 'source_control_integration');
SELECT idp_shared.ensure_feature_roles('platform', 'platform');
SELECT idp_shared.ensure_feature_roles('orchestration', 'orchestration');
SELECT idp_shared.ensure_feature_roles('routing', 'routing');
SELECT idp_shared.ensure_feature_roles('mesh', 'mesh');
SELECT idp_shared.ensure_feature_roles('server_deployment', 'server_deployment');
SELECT idp_shared.ensure_feature_roles('centralized_observability', 'centralized_observability');

-- Roles of features that have not migrated to the full role model yet (DML grants live in their migrations).
-- svc_platform_audit_trail_relay / svc_secrets_management_relay / svc_incident_management_worker are legacy cross-tenant
-- roles created by feature migrations; they are replaced by cdc_<feature> and tenant iteration (see docs).
DO $$
DECLARE
    role_name TEXT;
    role_list TEXT[] := ARRAY[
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
        'svc_deployment_strategies',
        'svc_self_service_provisioning',
        'svc_infrastructure_as_code',
        'svc_service_templates',
        'svc_slo_management',
        'svc_platform_worker',
        'svc_source_control_integration_relay',
        'cdc_kubernetes_workload_provisioning',
        'cdc_self_service_provisioning'
    ];
BEGIN
    FOREACH role_name IN ARRAY role_list LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = role_name) THEN
            EXECUTE format('CREATE ROLE %I NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS', role_name);
        END IF;
    END LOOP;
    FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname LIKE 'svc\_%' AND rolname <> 'svc_platform_worker' AND rolname <> 'svc_orchestration' AND rolname NOT LIKE '%\_relay' AND NOT rolcanlogin LOOP
        EXECUTE format('GRANT %I TO svc_platform_worker', role_name);
    END LOOP;
END $$;

DO $$
DECLARE
    role_name TEXT;
    v_app_pw  TEXT := nullif(current_setting('idp.gateway_password', true), '');
BEGIN
    IF coalesce(current_setting('idp.env', true), '') NOT IN ('development', 'test') AND v_app_pw IS NULL THEN
        RETURN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_gateway') THEN
        CREATE ROLE idp_gateway LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOINHERIT;
    END IF;
    IF v_app_pw IS NOT NULL THEN
        EXECUTE format('ALTER ROLE idp_gateway PASSWORD %L', v_app_pw);
    END IF;
    FOR role_name IN SELECT rolname FROM pg_roles WHERE (rolname LIKE 'svc\_%' OR rolname LIKE 'cdc\_%') AND NOT rolcanlogin LOOP
        EXECUTE format('GRANT %I TO idp_gateway', role_name);
    END LOOP;
END $$;

-- Legacy shared login idp_app held every svc_* role (DC-170 / INV-02 violation). Cutover: revoke all memberships.
-- Production sets idp.revoke_legacy_app=on once each service connects with its own svc_<feature> login.
DO $$
DECLARE
    m record;
    v_cutover boolean := coalesce(current_setting('idp.revoke_legacy_app', true), '') = 'on'
                         OR coalesce(current_setting('idp.env', true), '') = 'development';
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_app') THEN
        RETURN;
    END IF;
    FOR m IN SELECT r.rolname FROM pg_auth_members am
             JOIN pg_roles r ON r.oid = am.roleid JOIN pg_roles g ON g.oid = am.member
             WHERE g.rolname = 'idp_app' AND r.rolname LIKE 'svc\_%' LOOP
        IF v_cutover THEN
            EXECUTE format('REVOKE %I FROM idp_app', m.rolname);
        ELSE
            RAISE WARNING 'legacy login idp_app still holds %; set idp.revoke_legacy_app=on after per-service logins are live', m.rolname;
        END IF;
    END LOOP;
END $$;

-- Development only: the modular monolith shares one pool and switches roles per transaction (SET LOCAL ROLE), so a single
-- non-superuser, non-BYPASSRLS gateway login holds the svc_* roles. Never created outside development.
DO $$
DECLARE
    role_name TEXT;
    v_password TEXT := nullif(current_setting('idp.gateway_password', true), '');
BEGIN
    IF coalesce(current_setting('idp.env', true), '') <> 'development' THEN
        RETURN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_dev_gateway') THEN
        CREATE ROLE idp_dev_gateway LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOINHERIT;
    END IF;
    IF v_password IS NOT NULL THEN
        EXECUTE format('ALTER ROLE idp_dev_gateway PASSWORD %L', v_password);
    END IF;
    FOR role_name IN SELECT rolname FROM pg_roles WHERE (rolname LIKE 'svc\_%' OR rolname LIKE 'cdc\_%') AND NOT rolcanlogin LOOP
        EXECUTE format('GRANT %I TO idp_dev_gateway', role_name);
    END LOOP;
END $$;

-- Read-only login for the Postgres metrics exporter. Its password is provisioned per environment, never committed.
DO $$
DECLARE
    v_password TEXT := nullif(current_setting('idp.monitor_password', true), '');
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_monitor') THEN
        CREATE ROLE idp_monitor LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
    END IF;
    GRANT pg_monitor TO idp_monitor;
    IF v_password IS NOT NULL THEN
        EXECUTE format('ALTER ROLE idp_monitor PASSWORD %L', v_password);
    END IF;
END $$;
