-- Shared tenancy helpers (DC-72, DC-73, DC-170). One-line RLS adoption for features; see docs/database/roles-and-tenancy.md.
SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE SCHEMA IF NOT EXISTS idp_shared;

CREATE OR REPLACE FUNCTION idp_shared.current_tenant_id() RETURNS uuid
LANGUAGE sql STABLE PARALLEL SAFE
SET search_path = pg_catalog, pg_temp
AS $$ SELECT current_setting('app.tenant_id')::uuid $$;

CREATE OR REPLACE FUNCTION idp_shared.current_tenant_text() RETURNS text
LANGUAGE plpgsql STABLE PARALLEL SAFE
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_tenant text := current_setting('app.tenant_id');
BEGIN
    IF v_tenant IS NULL OR btrim(v_tenant) = '' THEN
        RAISE EXCEPTION 'tenant context missing: app.tenant_id is empty' USING ERRCODE = '22023';
    END IF;
    RETURN v_tenant;
END;
$$;

CREATE OR REPLACE FUNCTION idp_shared.apply_tenant_isolation(
    p_table regclass, p_roles name[], p_tenant_column name DEFAULT 'tenant_id', p_tenant_is_uuid boolean DEFAULT true)
RETURNS void
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_relname text := (SELECT relname FROM pg_class WHERE oid = p_table);
    v_policy  text := v_relname || '_tenant_isolation';
    v_expr    text;
    v_roles   text;
BEGIN
    IF p_roles IS NULL OR cardinality(p_roles) = 0 THEN
        RAISE EXCEPTION 'apply_tenant_isolation requires at least one role' USING ERRCODE = '22023';
    END IF;
    IF length(v_policy) > 63 THEN
        RAISE EXCEPTION 'policy name % exceeds 63 characters', v_policy USING ERRCODE = '22023';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid = p_table AND attname = p_tenant_column AND NOT attisdropped) THEN
        RAISE EXCEPTION 'table % has no column %', p_table, p_tenant_column USING ERRCODE = '42703';
    END IF;
    v_expr := format('%I = %s', p_tenant_column,
                     CASE WHEN p_tenant_is_uuid THEN 'idp_shared.current_tenant_id()' ELSE 'idp_shared.current_tenant_text()' END);
    SELECT string_agg(quote_ident(r), ', ') INTO v_roles FROM unnest(p_roles) AS r;
    EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', p_table);
    EXECUTE format('ALTER TABLE %s FORCE ROW LEVEL SECURITY', p_table);
    EXECUTE format('DROP POLICY IF EXISTS %I ON %s', v_policy, p_table);
    EXECUTE format('CREATE POLICY %I ON %s FOR ALL TO %s USING (%s) WITH CHECK (%s)', v_policy, p_table, v_roles, v_expr, v_expr);
END;
$$;

CREATE OR REPLACE FUNCTION idp_shared.apply_outbox_relay_policy(p_table regclass, p_relay_role name)
RETURNS void
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_relname text := (SELECT relname FROM pg_class WHERE oid = p_table);
    v_policy  text := v_relname || '_relay_select';
BEGIN
    IF p_relay_role::text !~ '^cdc_[a-z][a-z0-9_]*$' THEN
        RAISE EXCEPTION 'relay role % must be named cdc_<feature> (DC-170)', p_relay_role USING ERRCODE = '22023';
    END IF;
    IF v_relname !~ 'outbox' THEN
        RAISE EXCEPTION 'cross-tenant relay access is allowed on outbox tables only, not %', p_table USING ERRCODE = '22023';
    END IF;
    IF length(v_policy) > 63 THEN
        RAISE EXCEPTION 'policy name % exceeds 63 characters', v_policy USING ERRCODE = '22023';
    END IF;
    EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', p_table);
    EXECUTE format('ALTER TABLE %s FORCE ROW LEVEL SECURITY', p_table);
    EXECUTE format('DROP POLICY IF EXISTS %I ON %s', v_policy, p_table);
    EXECUTE format('CREATE POLICY %I ON %s FOR SELECT TO %I USING (true)', v_policy, p_table, p_relay_role);
    EXECUTE format('GRANT SELECT ON %s TO %I', p_table, p_relay_role);
END;
$$;

REVOKE ALL ON FUNCTION idp_shared.apply_tenant_isolation(regclass, name[], name, boolean) FROM PUBLIC;
REVOKE ALL ON FUNCTION idp_shared.apply_outbox_relay_policy(regclass, name) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION idp_shared.current_tenant_id() TO PUBLIC;
GRANT EXECUTE ON FUNCTION idp_shared.current_tenant_text() TO PUBLIC;
