-- migration:      20261229100500
-- description:    enforce Wave 2 Data Contract v2.0 parity (DC-21/50/60/62/63/71/132 named constraints, triggers, universal tenant_ref FKs, full offboard_tenant)
-- author:         platform-core
-- date:           2026-12-29T10:05:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 30s

SET lock_timeout = '3s';
SET statement_timeout = '30s';

CREATE OR REPLACE FUNCTION idp_shared.guard_immutable_identity() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_old jsonb := to_jsonb(OLD);
    v_new jsonb := to_jsonb(NEW);
    v_col text;
BEGIN
    FOREACH v_col IN ARRAY ARRAY['id', 'public_id', 'tenant_id', 'tenant_ref', 'correlation_id', 'created_at'] LOOP
        IF (v_old ? v_col) AND (v_new ? v_col) AND (v_old -> v_col IS DISTINCT FROM v_new -> v_col) THEN
            RAISE EXCEPTION 'DC-21 violation: column %.%.% is immutable', TG_TABLE_SCHEMA, TG_TABLE_NAME, v_col USING ERRCODE = '23514';
        END IF;
    END LOOP;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION idp_shared.bump_version() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
BEGIN
    IF NEW.version IS NOT DISTINCT FROM OLD.version THEN
        NEW.version := OLD.version + 1;
    ELSIF NEW.version <> OLD.version + 1 THEN
        RAISE EXCEPTION 'optimistic version conflict on %.%: expected %, got %', TG_TABLE_SCHEMA, TG_TABLE_NAME, OLD.version + 1, NEW.version USING ERRCODE = '40001';
    END IF;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION idp_shared.touch_updated_at() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
BEGIN
    IF NEW.updated_at IS NOT DISTINCT FROM OLD.updated_at OR NEW.updated_at <= OLD.updated_at THEN
        NEW.updated_at := GREATEST(clock_timestamp(), OLD.updated_at + interval '1 microsecond');
    END IF;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION idp_shared.pg_typeof_tenant_is_uuid(p_schema name) RETURNS boolean
LANGUAGE sql STABLE
SET search_path = pg_catalog, pg_temp
AS $$
    SELECT EXISTS (
        SELECT 1 FROM pg_attribute a
        WHERE a.attrelid = to_regclass(format('%I.tenant_ref', p_schema))
          AND a.attname = 'tenant_id' AND a.atttypid = 'uuid'::regtype
    )
$$;

CREATE OR REPLACE FUNCTION idp_shared.ensure_active_tenant_ref() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_row jsonb := to_jsonb(NEW);
    v_col text := COALESCE(NULLIF(TG_ARGV[0], ''), 'tenant_id');
    v_tenant text := btrim(COALESCE(v_row ->> v_col, ''));
    v_status text;
BEGIN
    IF v_tenant = '' THEN
        RAISE EXCEPTION 'DC-71 violation: %.%.% must be non-empty', TG_TABLE_SCHEMA, TG_TABLE_NAME, v_col USING ERRCODE = '23514';
    END IF;
    IF idp_shared.pg_typeof_tenant_is_uuid(TG_TABLE_SCHEMA) THEN
        EXECUTE format('INSERT INTO %I.tenant_ref (tenant_id, status) VALUES ($1::uuid, ''ACTIVE'') ON CONFLICT (tenant_id) DO NOTHING', TG_TABLE_SCHEMA) USING v_tenant;
        EXECUTE format('SELECT status FROM %I.tenant_ref WHERE tenant_id = $1::uuid', TG_TABLE_SCHEMA) INTO v_status USING v_tenant;
    ELSE
        EXECUTE format('INSERT INTO %I.tenant_ref (tenant_id, status) VALUES ($1, ''ACTIVE'') ON CONFLICT (tenant_id) DO NOTHING', TG_TABLE_SCHEMA) USING v_tenant;
        EXECUTE format('SELECT status FROM %I.tenant_ref WHERE tenant_id = $1', TG_TABLE_SCHEMA) INTO v_status USING v_tenant;
    END IF;
    IF v_status IS DISTINCT FROM 'ACTIVE' THEN
        RAISE EXCEPTION 'DC-71 violation: tenant % is % in %.tenant_ref', v_tenant, COALESCE(v_status, 'MISSING'), TG_TABLE_SCHEMA USING ERRCODE = '42501';
    END IF;
    RETURN NEW;
END;
$$;

-- DC-50: Rename all auto-generated CHECK and FOREIGN KEY constraints to deterministic named identifiers
DO $$
DECLARE
    rec RECORD;
    v_cols text;
    v_suffix text;
    v_base text;
    v_candidate text;
    v_seq int;
BEGIN
    FOR rec IN
        SELECT c.oid, c.conrelid, n.nspname, r.relname, c.conname, c.contype, c.conkey
        FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname IN ('automated_rollback', 'cost_allocation', 'deployment_orchestrator', 'deployment_strategies', 'disaster_recovery', 'environment_management', 'gitops_reconciliation', 'identity_integration', 'image_security', 'incident_management', 'infrastructure_as_code', 'kubernetes_workload_provisioning', 'mesh', 'platform', 'platform_audit_trail', 'platform_regime', 'policy_as_code', 'role_based_access_control', 'routing', 'secrets_management', 'self_service_provisioning', 'service_catalog', 'service_templates', 'slo_management', 'source_control_integration')
          AND r.relkind IN ('r', 'p')
          AND r.relispartition = false
          AND c.contype IN ('c', 'f')
          AND (c.conname ~ '_check[0-9]*$' OR c.conname ~ '_fkey[0-9]*$')
        ORDER BY n.nspname, r.relname, c.conname
    LOOP
        SELECT string_agg(a.attname, '_' ORDER BY u.ord) INTO v_cols
        FROM unnest(rec.conkey) WITH ORDINALITY AS u(attnum, ord)
        JOIN pg_attribute a ON a.attrelid = rec.conrelid AND a.attnum = u.attnum;
        v_suffix := CASE WHEN rec.contype = 'c' THEN 'ck' ELSE 'fk' END;
        v_base := left(rec.relname || '_' || COALESCE(NULLIF(v_cols, ''), 'row'), 54) || '_' || v_suffix;
        v_candidate := v_base;
        v_seq := 1;
        WHILE EXISTS (
            SELECT 1 FROM pg_constraint existing
            JOIN pg_class cr ON cr.oid = existing.conrelid
            JOIN pg_namespace cn ON cn.oid = cr.relnamespace
            WHERE cn.nspname = rec.nspname AND existing.conname = v_candidate AND existing.oid <> rec.oid
        ) LOOP
            v_seq := v_seq + 1;
            v_candidate := left(v_base, 60 - length(v_seq::text)) || '_' || v_seq::text;
        END LOOP;
        EXECUTE format('ALTER TABLE %I.%I RENAME CONSTRAINT %I TO %I', rec.nspname, rec.relname, rec.conname, v_candidate);
    END LOOP;
END $$;

-- DC-21 / DC-62 / DC-63: Attach immutability, version, and updated_at triggers across mutable tables missing them
DO $$
DECLARE
    rec RECORD;
    v_has_imm boolean;
    v_has_ver boolean;
    v_has_upd boolean;
BEGIN
    FOR rec IN
        SELECT n.nspname, c.relname, c.oid,
            EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname IN ('id', 'public_id', 'tenant_id', 'tenant_ref', 'correlation_id', 'created_at') AND NOT a.attisdropped) AS has_id_cols,
            EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'version' AND a.atttypid IN ('int2'::regtype, 'int4'::regtype, 'int8'::regtype) AND NOT a.attisdropped) AS has_version,
            EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'updated_at' AND NOT a.attisdropped) AS has_updated_at
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname IN ('automated_rollback', 'cost_allocation', 'deployment_orchestrator', 'deployment_strategies', 'disaster_recovery', 'environment_management', 'gitops_reconciliation', 'identity_integration', 'image_security', 'incident_management', 'infrastructure_as_code', 'kubernetes_workload_provisioning', 'mesh', 'platform', 'platform_audit_trail', 'platform_regime', 'policy_as_code', 'role_based_access_control', 'routing', 'secrets_management', 'self_service_provisioning', 'service_catalog', 'service_templates', 'slo_management', 'source_control_integration')
          AND c.relkind IN ('r', 'p')
          AND c.relispartition = false
          AND c.relname <> 'tenant_ref'
          AND c.relname NOT IN ('outbox', 'processed_events', 'webhook_inbox', 'operation_ledger', 'audit_events', 'audit_chain_roots', 'audit_outbox', 'secrets_outbox', 'source_control_outbox', 'identity_outbox', 'template_outbox_events', 'slo_outbox_events', 'cluster_outbox_events', 'gitops_outbox_events', 'rbac_audit_outbox', 'retention_evidence', 'tenant_offboarding_events')
        ORDER BY n.nspname, c.relname
    LOOP
        SELECT
            EXISTS (
                SELECT 1 FROM pg_trigger tg JOIN pg_proc p ON p.oid = tg.tgfoid
                WHERE tg.tgrelid = rec.oid AND NOT tg.tgisinternal
                  AND (p.proname ~* 'immut|forbid|reject|guard' OR pg_get_triggerdef(tg.oid) ILIKE '%guard_immutable%')
            ),
            EXISTS (
                SELECT 1 FROM pg_trigger tg JOIN pg_proc p ON p.oid = tg.tgfoid
                WHERE tg.tgrelid = rec.oid AND NOT tg.tgisinternal
                  AND (p.proname ~* 'version|bump')
            ),
            EXISTS (
                SELECT 1 FROM pg_trigger tg JOIN pg_proc p ON p.oid = tg.tgfoid
                WHERE tg.tgrelid = rec.oid AND NOT tg.tgisinternal
                  AND (p.proname ~* 'touch|updated_at|bump|guard_update|before_write')
            )
        INTO v_has_imm, v_has_ver, v_has_upd;

        IF rec.has_id_cols AND NOT v_has_imm THEN
            IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid = rec.oid AND tgname = 'trg_aa_idp_guard_immutable_identity') THEN
                EXECUTE format('CREATE TRIGGER trg_aa_idp_guard_immutable_identity BEFORE UPDATE ON %I.%I FOR EACH ROW EXECUTE FUNCTION idp_shared.guard_immutable_identity()', rec.nspname, rec.relname);
            END IF;
        END IF;
        IF rec.has_version AND NOT v_has_ver THEN
            IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid = rec.oid AND tgname = 'trg_ab_idp_bump_version') THEN
                EXECUTE format('CREATE TRIGGER trg_ab_idp_bump_version BEFORE UPDATE ON %I.%I FOR EACH ROW EXECUTE FUNCTION idp_shared.bump_version()', rec.nspname, rec.relname);
            END IF;
        END IF;
        IF rec.has_updated_at AND NOT v_has_upd THEN
            IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid = rec.oid AND tgname = 'trg_ac_idp_touch_updated_at') THEN
                EXECUTE format('CREATE TRIGGER trg_ac_idp_touch_updated_at BEFORE UPDATE ON %I.%I FOR EACH ROW EXECUTE FUNCTION idp_shared.touch_updated_at()', rec.nspname, rec.relname);
            END IF;
        END IF;
    END LOOP;
END $$;

-- DC-71: Universal tenant_ref tables, RLS, grants, backfill, ON DELETE RESTRICT FKs, and active-tenant insert guards
DO $$
DECLARE
    v_con name;
BEGIN
    FOR v_con IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname = 'automated_rollback' AND r.relname = 'tenant_ref' AND c.contype = 'c'
          AND pg_get_constraintdef(c.oid) ILIKE '%status%'
    LOOP
        EXECUTE format('ALTER TABLE automated_rollback.tenant_ref DROP CONSTRAINT IF EXISTS %I', v_con);
    END LOOP;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname = 'automated_rollback' AND r.relname = 'tenant_ref' AND c.conname = 'tenant_ref_status_ck'
    ) THEN
        ALTER TABLE automated_rollback.tenant_ref ADD CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'));
    END IF;
END $$;
DO $$
DECLARE
    v_con name;
BEGIN
    FOR v_con IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname = 'identity_integration' AND r.relname = 'tenant_ref' AND c.contype = 'c'
          AND pg_get_constraintdef(c.oid) ILIKE '%status%'
    LOOP
        EXECUTE format('ALTER TABLE identity_integration.tenant_ref DROP CONSTRAINT IF EXISTS %I', v_con);
    END LOOP;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname = 'identity_integration' AND r.relname = 'tenant_ref' AND c.conname = 'tenant_ref_status_ck'
    ) THEN
        ALTER TABLE identity_integration.tenant_ref ADD CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'));
    END IF;
END $$;
DO $$
DECLARE
    v_con name;
BEGIN
    FOR v_con IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname = 'image_security' AND r.relname = 'tenant_ref' AND c.contype = 'c'
          AND pg_get_constraintdef(c.oid) ILIKE '%status%'
    LOOP
        EXECUTE format('ALTER TABLE image_security.tenant_ref DROP CONSTRAINT IF EXISTS %I', v_con);
    END LOOP;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname = 'image_security' AND r.relname = 'tenant_ref' AND c.conname = 'tenant_ref_status_ck'
    ) THEN
        ALTER TABLE image_security.tenant_ref ADD CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'));
    END IF;
END $$;
DO $$
DECLARE
    v_con name;
BEGIN
    FOR v_con IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname = 'service_templates' AND r.relname = 'tenant_ref' AND c.contype = 'c'
          AND pg_get_constraintdef(c.oid) ILIKE '%status%'
    LOOP
        EXECUTE format('ALTER TABLE service_templates.tenant_ref DROP CONSTRAINT IF EXISTS %I', v_con);
    END LOOP;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname = 'service_templates' AND r.relname = 'tenant_ref' AND c.conname = 'tenant_ref_status_ck'
    ) THEN
        ALTER TABLE service_templates.tenant_ref ADD CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'));
    END IF;
END $$;
DO $$
DECLARE
    v_con name;
BEGIN
    FOR v_con IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname = 'slo_management' AND r.relname = 'tenant_ref' AND c.contype = 'c'
          AND pg_get_constraintdef(c.oid) ILIKE '%status%'
    LOOP
        EXECUTE format('ALTER TABLE slo_management.tenant_ref DROP CONSTRAINT IF EXISTS %I', v_con);
    END LOOP;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname = 'slo_management' AND r.relname = 'tenant_ref' AND c.conname = 'tenant_ref_status_ck'
    ) THEN
        ALTER TABLE slo_management.tenant_ref ADD CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'));
    END IF;
END $$;
DO $$
DECLARE
    v_con name;
BEGIN
    FOR v_con IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname = 'source_control_integration' AND r.relname = 'tenant_ref' AND c.contype = 'c'
          AND pg_get_constraintdef(c.oid) ILIKE '%status%'
    LOOP
        EXECUTE format('ALTER TABLE source_control_integration.tenant_ref DROP CONSTRAINT IF EXISTS %I', v_con);
    END LOOP;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint c
        JOIN pg_class r ON r.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = r.relnamespace
        WHERE n.nspname = 'source_control_integration' AND r.relname = 'tenant_ref' AND c.conname = 'tenant_ref_status_ck'
    ) THEN
        ALTER TABLE source_control_integration.tenant_ref ADD CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'));
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS cost_allocation.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE cost_allocation.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE cost_allocation.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS cost_allocation_tenant_ref_isolation ON cost_allocation.tenant_ref;
CREATE POLICY cost_allocation_tenant_ref_isolation ON cost_allocation.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS cost_allocation_tenant_ref_platform_worker ON cost_allocation.tenant_ref;
CREATE POLICY cost_allocation_tenant_ref_platform_worker ON cost_allocation.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_cost_allocation') THEN
        GRANT SELECT, INSERT, UPDATE ON cost_allocation.tenant_ref TO svc_cost_allocation;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON cost_allocation.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON cost_allocation.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS deployment_orchestrator.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE deployment_orchestrator.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS deployment_orchestrator_tenant_ref_isolation ON deployment_orchestrator.tenant_ref;
CREATE POLICY deployment_orchestrator_tenant_ref_isolation ON deployment_orchestrator.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS deployment_orchestrator_tenant_ref_platform_worker ON deployment_orchestrator.tenant_ref;
CREATE POLICY deployment_orchestrator_tenant_ref_platform_worker ON deployment_orchestrator.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_deployment_orchestrator') THEN
        GRANT SELECT, INSERT, UPDATE ON deployment_orchestrator.tenant_ref TO svc_deployment_orchestrator;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON deployment_orchestrator.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON deployment_orchestrator.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS deployment_strategies.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE deployment_strategies.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_strategies.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS deployment_strategies_tenant_ref_isolation ON deployment_strategies.tenant_ref;
CREATE POLICY deployment_strategies_tenant_ref_isolation ON deployment_strategies.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS deployment_strategies_tenant_ref_platform_worker ON deployment_strategies.tenant_ref;
CREATE POLICY deployment_strategies_tenant_ref_platform_worker ON deployment_strategies.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_deployment_strategies') THEN
        GRANT SELECT, INSERT, UPDATE ON deployment_strategies.tenant_ref TO svc_deployment_strategies;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON deployment_strategies.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON deployment_strategies.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS disaster_recovery.tenant_ref (
    tenant_id UUID NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE disaster_recovery.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE disaster_recovery.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS disaster_recovery_tenant_ref_isolation ON disaster_recovery.tenant_ref;
CREATE POLICY disaster_recovery_tenant_ref_isolation ON disaster_recovery.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_id())
    WITH CHECK (tenant_id = idp_shared.current_tenant_id());
DROP POLICY IF EXISTS disaster_recovery_tenant_ref_platform_worker ON disaster_recovery.tenant_ref;
CREATE POLICY disaster_recovery_tenant_ref_platform_worker ON disaster_recovery.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_disaster_recovery') THEN
        GRANT SELECT, INSERT, UPDATE ON disaster_recovery.tenant_ref TO svc_disaster_recovery;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON disaster_recovery.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON disaster_recovery.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS environment_management.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE environment_management.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS environment_management_tenant_ref_isolation ON environment_management.tenant_ref;
CREATE POLICY environment_management_tenant_ref_isolation ON environment_management.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS environment_management_tenant_ref_platform_worker ON environment_management.tenant_ref;
CREATE POLICY environment_management_tenant_ref_platform_worker ON environment_management.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_environment_management') THEN
        GRANT SELECT, INSERT, UPDATE ON environment_management.tenant_ref TO svc_environment_management;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON environment_management.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON environment_management.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS gitops_reconciliation.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE gitops_reconciliation.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE gitops_reconciliation.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS gitops_reconciliation_tenant_ref_isolation ON gitops_reconciliation.tenant_ref;
CREATE POLICY gitops_reconciliation_tenant_ref_isolation ON gitops_reconciliation.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS gitops_reconciliation_tenant_ref_platform_worker ON gitops_reconciliation.tenant_ref;
CREATE POLICY gitops_reconciliation_tenant_ref_platform_worker ON gitops_reconciliation.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_gitops_reconciliation') THEN
        GRANT SELECT, INSERT, UPDATE ON gitops_reconciliation.tenant_ref TO svc_gitops_reconciliation;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON gitops_reconciliation.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON gitops_reconciliation.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS incident_management.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE incident_management.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_management.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS incident_management_tenant_ref_isolation ON incident_management.tenant_ref;
CREATE POLICY incident_management_tenant_ref_isolation ON incident_management.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS incident_management_tenant_ref_platform_worker ON incident_management.tenant_ref;
CREATE POLICY incident_management_tenant_ref_platform_worker ON incident_management.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_incident_management') THEN
        GRANT SELECT, INSERT, UPDATE ON incident_management.tenant_ref TO svc_incident_management;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON incident_management.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON incident_management.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS infrastructure_as_code.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE infrastructure_as_code.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE infrastructure_as_code.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS infrastructure_as_code_tenant_ref_isolation ON infrastructure_as_code.tenant_ref;
CREATE POLICY infrastructure_as_code_tenant_ref_isolation ON infrastructure_as_code.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS infrastructure_as_code_tenant_ref_platform_worker ON infrastructure_as_code.tenant_ref;
CREATE POLICY infrastructure_as_code_tenant_ref_platform_worker ON infrastructure_as_code.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_infrastructure_as_code') THEN
        GRANT SELECT, INSERT, UPDATE ON infrastructure_as_code.tenant_ref TO svc_infrastructure_as_code;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON infrastructure_as_code.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON infrastructure_as_code.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS kubernetes_workload_provisioning.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE kubernetes_workload_provisioning.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE kubernetes_workload_provisioning.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS kubernetes_workload_provisioning_tenant_ref_isolation ON kubernetes_workload_provisioning.tenant_ref;
CREATE POLICY kubernetes_workload_provisioning_tenant_ref_isolation ON kubernetes_workload_provisioning.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS kubernetes_workload_provisioning_tenant_ref_platform_worker ON kubernetes_workload_provisioning.tenant_ref;
CREATE POLICY kubernetes_workload_provisioning_tenant_ref_platform_worker ON kubernetes_workload_provisioning.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_kubernetes_workload_provisioning') THEN
        GRANT SELECT, INSERT, UPDATE ON kubernetes_workload_provisioning.tenant_ref TO svc_kubernetes_workload_provisioning;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON kubernetes_workload_provisioning.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON kubernetes_workload_provisioning.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS mesh.tenant_ref (
    tenant_id UUID NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE mesh.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE mesh.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS mesh_tenant_ref_isolation ON mesh.tenant_ref;
CREATE POLICY mesh_tenant_ref_isolation ON mesh.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_id())
    WITH CHECK (tenant_id = idp_shared.current_tenant_id());
DROP POLICY IF EXISTS mesh_tenant_ref_platform_worker ON mesh.tenant_ref;
CREATE POLICY mesh_tenant_ref_platform_worker ON mesh.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_mesh') THEN
        GRANT SELECT, INSERT, UPDATE ON mesh.tenant_ref TO svc_mesh;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON mesh.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON mesh.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS platform_audit_trail.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE platform_audit_trail.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_audit_trail.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS platform_audit_trail_tenant_ref_isolation ON platform_audit_trail.tenant_ref;
CREATE POLICY platform_audit_trail_tenant_ref_isolation ON platform_audit_trail.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS platform_audit_trail_tenant_ref_platform_worker ON platform_audit_trail.tenant_ref;
CREATE POLICY platform_audit_trail_tenant_ref_platform_worker ON platform_audit_trail.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_audit_trail') THEN
        GRANT SELECT, INSERT, UPDATE ON platform_audit_trail.tenant_ref TO svc_platform_audit_trail;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON platform_audit_trail.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON platform_audit_trail.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS platform_regime.tenant_ref (
    tenant_id TEXT NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE platform_regime.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_regime.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS platform_regime_tenant_ref_isolation ON platform_regime.tenant_ref;
CREATE POLICY platform_regime_tenant_ref_isolation ON platform_regime.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS platform_regime_tenant_ref_platform_worker ON platform_regime.tenant_ref;
CREATE POLICY platform_regime_tenant_ref_platform_worker ON platform_regime.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_regime') THEN
        GRANT SELECT, INSERT, UPDATE ON platform_regime.tenant_ref TO svc_platform_regime;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON platform_regime.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON platform_regime.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS policy_as_code.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE policy_as_code.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE policy_as_code.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS policy_as_code_tenant_ref_isolation ON policy_as_code.tenant_ref;
CREATE POLICY policy_as_code_tenant_ref_isolation ON policy_as_code.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS policy_as_code_tenant_ref_platform_worker ON policy_as_code.tenant_ref;
CREATE POLICY policy_as_code_tenant_ref_platform_worker ON policy_as_code.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_policy_as_code') THEN
        GRANT SELECT, INSERT, UPDATE ON policy_as_code.tenant_ref TO svc_policy_as_code;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON policy_as_code.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON policy_as_code.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS role_based_access_control.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE role_based_access_control.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_based_access_control.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS role_based_access_control_tenant_ref_isolation ON role_based_access_control.tenant_ref;
CREATE POLICY role_based_access_control_tenant_ref_isolation ON role_based_access_control.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS role_based_access_control_tenant_ref_platform_worker ON role_based_access_control.tenant_ref;
CREATE POLICY role_based_access_control_tenant_ref_platform_worker ON role_based_access_control.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_role_based_access_control') THEN
        GRANT SELECT, INSERT, UPDATE ON role_based_access_control.tenant_ref TO svc_role_based_access_control;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON role_based_access_control.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON role_based_access_control.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS routing.tenant_ref (
    tenant_id UUID NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE routing.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE routing.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS routing_tenant_ref_isolation ON routing.tenant_ref;
CREATE POLICY routing_tenant_ref_isolation ON routing.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_id())
    WITH CHECK (tenant_id = idp_shared.current_tenant_id());
DROP POLICY IF EXISTS routing_tenant_ref_platform_worker ON routing.tenant_ref;
CREATE POLICY routing_tenant_ref_platform_worker ON routing.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_routing') THEN
        GRANT SELECT, INSERT, UPDATE ON routing.tenant_ref TO svc_routing;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON routing.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON routing.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS secrets_management.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE secrets_management.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE secrets_management.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS secrets_management_tenant_ref_isolation ON secrets_management.tenant_ref;
CREATE POLICY secrets_management_tenant_ref_isolation ON secrets_management.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS secrets_management_tenant_ref_platform_worker ON secrets_management.tenant_ref;
CREATE POLICY secrets_management_tenant_ref_platform_worker ON secrets_management.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_secrets_management') THEN
        GRANT SELECT, INSERT, UPDATE ON secrets_management.tenant_ref TO svc_secrets_management;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON secrets_management.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON secrets_management.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS self_service_provisioning.tenant_ref (
    tenant_id TEXT NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE self_service_provisioning.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS self_service_provisioning_tenant_ref_isolation ON self_service_provisioning.tenant_ref;
CREATE POLICY self_service_provisioning_tenant_ref_isolation ON self_service_provisioning.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS self_service_provisioning_tenant_ref_platform_worker ON self_service_provisioning.tenant_ref;
CREATE POLICY self_service_provisioning_tenant_ref_platform_worker ON self_service_provisioning.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_self_service_provisioning') THEN
        GRANT SELECT, INSERT, UPDATE ON self_service_provisioning.tenant_ref TO svc_self_service_provisioning;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON self_service_provisioning.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON self_service_provisioning.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS service_catalog.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);
ALTER TABLE service_catalog.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_catalog.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS service_catalog_tenant_ref_isolation ON service_catalog.tenant_ref;
CREATE POLICY service_catalog_tenant_ref_isolation ON service_catalog.tenant_ref
    FOR ALL
    USING (tenant_id = idp_shared.current_tenant_text())
    WITH CHECK (tenant_id = idp_shared.current_tenant_text());
DROP POLICY IF EXISTS service_catalog_tenant_ref_platform_worker ON service_catalog.tenant_ref;
CREATE POLICY service_catalog_tenant_ref_platform_worker ON service_catalog.tenant_ref
    FOR ALL TO svc_platform_worker
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_service_catalog') THEN
        GRANT SELECT, INSERT, UPDATE ON service_catalog.tenant_ref TO svc_service_catalog;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON service_catalog.tenant_ref TO svc_platform_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT SELECT ON service_catalog.tenant_ref TO svc_outbox_relay;
    END IF;
END $$;

DO $$
DECLARE
    rec RECORD;
    v_col text;
    v_fk_name text;
    v_is_uuid_ref boolean;
    v_is_uuid_col boolean;
BEGIN
    FOR rec IN
        SELECT n.nspname, c.relname, c.oid,
            CASE
                WHEN EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped) THEN 'tenant_id'
                WHEN n.nspname = 'environment_management' AND EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'tenant_ref' AND NOT a.attisdropped) THEN 'tenant_ref'
                ELSE NULL
            END AS tcol
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname IN ('cost_allocation', 'deployment_orchestrator', 'deployment_strategies', 'disaster_recovery', 'environment_management', 'gitops_reconciliation', 'incident_management', 'infrastructure_as_code', 'kubernetes_workload_provisioning', 'mesh', 'platform_audit_trail', 'platform_regime', 'policy_as_code', 'role_based_access_control', 'routing', 'secrets_management', 'self_service_provisioning', 'service_catalog')
          AND c.relkind IN ('r', 'p')
          AND c.relispartition = false
          AND c.relname <> 'tenant_ref'
        ORDER BY n.nspname, c.relname
    LOOP
        IF rec.tcol IS NULL THEN
            CONTINUE;
        END IF;
        v_col := rec.tcol;
        -- A tenant column that defaults to '' holds platform-owned rows, which have no tenant.
        IF EXISTS (
            SELECT 1 FROM pg_attribute a
            JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
            WHERE a.attrelid = rec.oid AND a.attname = v_col
              AND starts_with(pg_get_expr(d.adbin, d.adrelid), quote_literal('') || '::')
        ) THEN
            CONTINUE;
        END IF;
        v_is_uuid_ref := idp_shared.pg_typeof_tenant_is_uuid(rec.nspname);
        SELECT t.typname = 'uuid' INTO v_is_uuid_col
        FROM pg_attribute a
        JOIN pg_type t ON t.oid = a.atttypid
        WHERE a.attrelid = rec.oid AND a.attname = v_col AND NOT a.attisdropped;

        IF v_is_uuid_ref <> v_is_uuid_col THEN
            CONTINUE;
        END IF;

        IF v_is_uuid_col THEN
            EXECUTE format('INSERT INTO %I.tenant_ref (tenant_id, status) SELECT DISTINCT %I, ''ACTIVE'' FROM %I.%I WHERE %I IS NOT NULL ON CONFLICT (tenant_id) DO NOTHING', rec.nspname, v_col, rec.nspname, rec.relname, v_col);
        ELSE
            EXECUTE format('INSERT INTO %I.tenant_ref (tenant_id, status) SELECT DISTINCT %I, ''ACTIVE'' FROM %I.%I WHERE %I IS NOT NULL AND btrim(%I) <> '''' ON CONFLICT (tenant_id) DO NOTHING', rec.nspname, v_col, rec.nspname, rec.relname, v_col, v_col);
        END IF;

        v_fk_name := left(rec.relname || '_' || v_col, 60) || '_fk';
        IF NOT EXISTS (
            SELECT 1 FROM pg_constraint fk
            WHERE fk.conrelid = rec.oid AND fk.contype = 'f'
              AND fk.confrelid = format('%I.tenant_ref', rec.nspname)::regclass
        ) THEN
            EXECUTE format('ALTER TABLE %I.%I ADD CONSTRAINT %I FOREIGN KEY (%I) REFERENCES %I.tenant_ref(tenant_id) ON DELETE RESTRICT NOT VALID', rec.nspname, rec.relname, v_fk_name, v_col, rec.nspname);
            BEGIN
                EXECUTE format('ALTER TABLE %I.%I VALIDATE CONSTRAINT %I', rec.nspname, rec.relname, v_fk_name);
            EXCEPTION WHEN foreign_key_violation OR check_violation THEN
                RAISE NOTICE 'Deferred VALIDATE CONSTRAINT %.%: %', rec.nspname, v_fk_name, SQLERRM;
            END;
        END IF;

        IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid = rec.oid AND tgname = 'trg_aa_idp_require_active_tenant') THEN
            EXECUTE format('CREATE TRIGGER trg_aa_idp_require_active_tenant BEFORE INSERT ON %I.%I FOR EACH ROW EXECUTE FUNCTION idp_shared.ensure_active_tenant_ref(%L)', rec.nspname, rec.relname, v_col);
        END IF;
    END LOOP;
END $$;

-- DC-132 / DC-134 / DAT-004.16: Full platform.offboard_tenant across all 24 feature schemas (respecting legal holds & preserving ledger tables)
CREATE OR REPLACE FUNCTION platform.offboard_tenant(p_tenant_id TEXT, p_batch_limit INT DEFAULT 1000)
RETURNS TEXT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, platform, pg_temp
AS $$
DECLARE
    v_limit INT := GREATEST(COALESCE(p_batch_limit, 1000), 1);
    v_deleted INT := 0;
    v_counts JSONB := '{}'::jsonb;
    v_has_more BOOLEAN := false;
    v_hold BOOLEAN := false;
    v_status TEXT;
BEGIN
    IF p_tenant_id IS NULL OR btrim(p_tenant_id) = '' THEN
        RAISE EXCEPTION 'p_tenant_id must be non-empty' USING ERRCODE = '22023';
    END IF;

    SELECT EXISTS (
        SELECT 1 FROM platform.legal_holds lh
        WHERE lh.tenant_id = p_tenant_id AND lh.released_at IS NULL
    ) INTO v_hold;

    IF v_hold THEN
        INSERT INTO platform.tenant_offboarding_events (tenant_id, status, deleted_rows)
        VALUES (p_tenant_id, 'BLOCKED_LEGAL_HOLD', v_counts);
        RETURN 'BLOCKED_LEGAL_HOLD';
    END IF;

    INSERT INTO automated_rollback.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO cost_allocation.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO deployment_orchestrator.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO deployment_strategies.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        INSERT INTO disaster_recovery.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id::uuid, 'OFFBOARDED', NOW())
        ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    END IF;
    INSERT INTO environment_management.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO gitops_reconciliation.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO identity_integration.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO image_security.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO incident_management.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO infrastructure_as_code.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO kubernetes_workload_provisioning.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        INSERT INTO mesh.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id::uuid, 'OFFBOARDED', NOW())
        ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    END IF;
    INSERT INTO platform_audit_trail.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO platform_regime.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO policy_as_code.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO role_based_access_control.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        INSERT INTO routing.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id::uuid, 'OFFBOARDED', NOW())
        ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    END IF;
    INSERT INTO secrets_management.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO self_service_provisioning.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO service_catalog.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO service_templates.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO slo_management.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();
    INSERT INTO source_control_integration.tenant_ref (tenant_id, status, updated_at) VALUES (p_tenant_id, 'OFFBOARDED', NOW())
    ON CONFLICT (tenant_id) DO UPDATE SET status = 'OFFBOARDED', updated_at = NOW();

    WITH doomed AS (
        SELECT ctid FROM automated_rollback.rollback_events WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM automated_rollback.rollback_events t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('automated_rollback.rollback_events', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM automated_rollback.rollback_settings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM automated_rollback.rollback_settings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('automated_rollback.rollback_settings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM automated_rollback.rollback_tenant_reasons WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM automated_rollback.rollback_tenant_reasons t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('automated_rollback.rollback_tenant_reasons', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM automated_rollback.service_freezes WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM automated_rollback.service_freezes t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('automated_rollback.service_freezes', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM cost_allocation.allocation_runs WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM cost_allocation.allocation_runs t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('cost_allocation.allocation_runs', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM cost_allocation.cloud_budgets WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM cost_allocation.cloud_budgets t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('cost_allocation.cloud_budgets', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM cost_allocation.cloud_cost_records WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM cost_allocation.cloud_cost_records t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('cost_allocation.cloud_cost_records', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM cost_allocation.tenant_billing_accounts WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM cost_allocation.tenant_billing_accounts t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('cost_allocation.tenant_billing_accounts', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.app_environments WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.app_environments t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.app_environments', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.app_storage_volumes WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.app_storage_volumes t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.app_storage_volumes', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.application_deployment_network WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.application_deployment_network t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.application_deployment_network', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.async_operations WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.async_operations t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.async_operations', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.build_artifacts WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.build_artifacts t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.build_artifacts', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.build_settings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.build_settings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.build_settings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.compose_projects WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.compose_projects t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.compose_projects', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.process_outcome WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.process_outcome t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.process_outcome', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.step_results WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.step_results t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.step_results', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_strategies.rollout_analysis_runs WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_strategies.rollout_analysis_runs t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_strategies.rollout_analysis_runs', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM disaster_recovery.dr_breakglass_grants WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM disaster_recovery.dr_breakglass_grants t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('disaster_recovery.dr_breakglass_grants', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM disaster_recovery.dr_drill_runs WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM disaster_recovery.dr_drill_runs t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('disaster_recovery.dr_drill_runs', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM disaster_recovery.dr_failback_operations WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM disaster_recovery.dr_failback_operations t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('disaster_recovery.dr_failback_operations', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM disaster_recovery.dr_failover_operations WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM disaster_recovery.dr_failover_operations t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('disaster_recovery.dr_failover_operations', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM disaster_recovery.dr_incidents WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM disaster_recovery.dr_incidents t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('disaster_recovery.dr_incidents', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM disaster_recovery.dr_plans WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM disaster_recovery.dr_plans t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('disaster_recovery.dr_plans', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM disaster_recovery.dr_restore_operations WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM disaster_recovery.dr_restore_operations t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('disaster_recovery.dr_restore_operations', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM environment_management.access_requests WHERE tenant_ref = p_tenant_id LIMIT v_limit
    )
    DELETE FROM environment_management.access_requests t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('environment_management.access_requests', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM environment_management.app_env_variables WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM environment_management.app_env_variables t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('environment_management.app_env_variables', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM environment_management.cidr_allocations WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM environment_management.cidr_allocations t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('environment_management.cidr_allocations', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM environment_management.cross_env_flows WHERE tenant_ref = p_tenant_id LIMIT v_limit
    )
    DELETE FROM environment_management.cross_env_flows t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('environment_management.cross_env_flows', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM environment_management.edge_settings WHERE tenant_ref = p_tenant_id LIMIT v_limit
    )
    DELETE FROM environment_management.edge_settings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('environment_management.edge_settings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM environment_management.ephemeral_previews WHERE tenant_ref = p_tenant_id LIMIT v_limit
    )
    DELETE FROM environment_management.ephemeral_previews t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('environment_management.ephemeral_previews', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM environment_management.promotions WHERE tenant_ref = p_tenant_id LIMIT v_limit
    )
    DELETE FROM environment_management.promotions t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('environment_management.promotions', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM environment_management.tenant_projects WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM environment_management.tenant_projects t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('environment_management.tenant_projects', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM gitops_reconciliation.gitops_reconciliations WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM gitops_reconciliation.gitops_reconciliations t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('gitops_reconciliation.gitops_reconciliations', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM gitops_reconciliation.gitops_secret_mechanisms WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM gitops_reconciliation.gitops_secret_mechanisms t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('gitops_reconciliation.gitops_secret_mechanisms', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM gitops_reconciliation.webhook_inbox WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM gitops_reconciliation.webhook_inbox t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('gitops_reconciliation.webhook_inbox', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM identity_integration.identity_ci_trusts WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM identity_integration.identity_ci_trusts t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('identity_integration.identity_ci_trusts', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM identity_integration.identity_group_mappings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM identity_integration.identity_group_mappings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('identity_integration.identity_group_mappings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM identity_integration.identity_issuers WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM identity_integration.identity_issuers t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('identity_integration.identity_issuers', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM identity_integration.identity_oidc_states WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM identity_integration.identity_oidc_states t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('identity_integration.identity_oidc_states', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM identity_integration.identity_revocation_markers WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM identity_integration.identity_revocation_markers t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('identity_integration.identity_revocation_markers', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM identity_integration.identity_sessions WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM identity_integration.identity_sessions t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('identity_integration.identity_sessions', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM identity_integration.identity_users WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM identity_integration.identity_users t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('identity_integration.identity_users', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM identity_integration.identity_workload_identities WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM identity_integration.identity_workload_identities t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('identity_integration.identity_workload_identities', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM image_security.digest_quarantines WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM image_security.digest_quarantines t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('image_security.digest_quarantines', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM image_security.image_scans WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM image_security.image_scans t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('image_security.image_scans', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM image_security.images WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM image_security.images t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('image_security.images', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM image_security.runtime_digest_inventory WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM image_security.runtime_digest_inventory t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('image_security.runtime_digest_inventory', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM image_security.security_waivers WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM image_security.security_waivers t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('image_security.security_waivers', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM image_security.vex_statements WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM image_security.vex_statements t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('image_security.vex_statements', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM incident_management.incidents WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM incident_management.incidents t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('incident_management.incidents', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM incident_management.webhook_inbox WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM incident_management.webhook_inbox t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('incident_management.webhook_inbox', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.connector_token_bindings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.connector_token_bindings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.connector_token_bindings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.drift_findings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.drift_findings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.drift_findings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.drift_reports WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.drift_reports t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.drift_reports', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.infrastructure_targets WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.infrastructure_targets t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.infrastructure_targets', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.infrastructure_templates WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.infrastructure_templates t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.infrastructure_templates', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.resources WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.resources t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.resources', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.runs WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.runs t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.runs', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.savings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.savings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.savings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.stacks WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.stacks t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.stacks', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.state_versions WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.state_versions t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.state_versions', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.tenant_settings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.tenant_settings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.tenant_settings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.terraform_modules WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.terraform_modules t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.terraform_modules', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.terraform_plans WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.terraform_plans t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.terraform_plans', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.terraform_program_runs WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.terraform_program_runs t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.terraform_program_runs', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.workspace_variables WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.workspace_variables t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.workspace_variables', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM kubernetes_workload_provisioning.docker_hosts WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM kubernetes_workload_provisioning.docker_hosts t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('kubernetes_workload_provisioning.docker_hosts', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM kubernetes_workload_provisioning.docker_settings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM kubernetes_workload_provisioning.docker_settings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('kubernetes_workload_provisioning.docker_settings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM kubernetes_workload_provisioning.workload_provisions WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM kubernetes_workload_provisioning.workload_provisions t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('kubernetes_workload_provisioning.workload_provisions', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM platform_regime.platform_regime_policies WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM platform_regime.platform_regime_policies t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('platform_regime.platform_regime_policies', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM policy_as_code.policy_exceptions WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM policy_as_code.policy_exceptions t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('policy_as_code.policy_exceptions', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM policy_as_code.policy_violations WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM policy_as_code.policy_violations t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('policy_as_code.policy_violations', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM policy_as_code.terraform_plan_checks WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM policy_as_code.terraform_plan_checks t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('policy_as_code.terraform_plan_checks', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM role_based_access_control.access_grants WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM role_based_access_control.access_grants t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('role_based_access_control.access_grants', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM role_based_access_control.rbac_user_bindings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM role_based_access_control.rbac_user_bindings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('role_based_access_control.rbac_user_bindings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.app_traffic_policy_retry_conditions WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.app_traffic_policy_retry_conditions t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.app_traffic_policy_retry_conditions', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.delivery_settings WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.delivery_settings t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.delivery_settings', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.egress_gateway_hosts WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.egress_gateway_hosts t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.egress_gateway_hosts', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.egress_gateway_servers WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.egress_gateway_servers t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.egress_gateway_servers', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.gateway_server_hosts WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.gateway_server_hosts t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.gateway_server_hosts', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.namespace_enrollments WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.namespace_enrollments t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.namespace_enrollments', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.network_changes WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.network_changes t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.network_changes', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.route_destinations WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.route_destinations t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.route_destinations', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.route_matches WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.route_matches t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.route_matches', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.service_entry_endpoints WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.service_entry_endpoints t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.service_entry_endpoints', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.service_entry_hosts WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.service_entry_hosts t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.service_entry_hosts', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.service_entry_ports WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.service_entry_ports t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.service_entry_ports', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.subset_labels WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.subset_labels t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.subset_labels', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.virtual_service_gateways WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.virtual_service_gateways t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.virtual_service_gateways', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.virtual_service_hosts WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.virtual_service_hosts t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.virtual_service_hosts', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM secrets_management.secret_bindings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM secrets_management.secret_bindings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('secrets_management.secret_bindings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM secrets_management.tenant_keys WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM secrets_management.tenant_keys t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('secrets_management.tenant_keys', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM self_service_provisioning.cloud_operations WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM self_service_provisioning.cloud_operations t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('self_service_provisioning.cloud_operations', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM self_service_provisioning.cloud_resources WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM self_service_provisioning.cloud_resources t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('self_service_provisioning.cloud_resources', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM self_service_provisioning.cluster_infrastructure_links WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM self_service_provisioning.cluster_infrastructure_links t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('self_service_provisioning.cluster_infrastructure_links', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM self_service_provisioning.dns_cooldowns WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM self_service_provisioning.dns_cooldowns t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('self_service_provisioning.dns_cooldowns', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM self_service_provisioning.gcp_connections WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM self_service_provisioning.gcp_connections t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('self_service_provisioning.gcp_connections', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM self_service_provisioning.provisioning_approvals WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM self_service_provisioning.provisioning_approvals t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('self_service_provisioning.provisioning_approvals', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM self_service_provisioning.provisioning_intents WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM self_service_provisioning.provisioning_intents t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('self_service_provisioning.provisioning_intents', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM self_service_provisioning.provisioning_reservations WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM self_service_provisioning.provisioning_reservations t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('self_service_provisioning.provisioning_reservations', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM self_service_provisioning.retention_decisions WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM self_service_provisioning.retention_decisions t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('self_service_provisioning.retention_decisions', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM self_service_provisioning.saga_locks WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM self_service_provisioning.saga_locks t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('self_service_provisioning.saga_locks', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM self_service_provisioning.tenant_capacity_ceilings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM self_service_provisioning.tenant_capacity_ceilings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('self_service_provisioning.tenant_capacity_ceilings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM service_catalog.async_operations WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM service_catalog.async_operations t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('service_catalog.async_operations', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM service_catalog.dns_settings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM service_catalog.dns_settings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('service_catalog.dns_settings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM service_catalog.domain_dns_record_values WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM service_catalog.domain_dns_record_values t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('service_catalog.domain_dns_record_values', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM service_catalog.service_descriptors WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM service_catalog.service_descriptors t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('service_catalog.service_descriptors', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM service_catalog.ssl_certificates WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM service_catalog.ssl_certificates t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('service_catalog.ssl_certificates', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM service_templates.template_instantiations WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM service_templates.template_instantiations t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('service_templates.template_instantiations', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM service_templates.template_upgrade_prs WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM service_templates.template_upgrade_prs t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('service_templates.template_upgrade_prs', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM slo_management.budget_overrides WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM slo_management.budget_overrides t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('slo_management.budget_overrides', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM slo_management.error_budget_freezes WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM slo_management.error_budget_freezes t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('slo_management.error_budget_freezes', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM slo_management.slo_alert_dispatches WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM slo_management.slo_alert_dispatches t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('slo_management.slo_alert_dispatches', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM source_control_integration.ci_bindings WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM source_control_integration.ci_bindings t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('source_control_integration.ci_bindings', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM source_control_integration.external_id_map WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM source_control_integration.external_id_map t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('source_control_integration.external_id_map', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM source_control_integration.webhook_inbox WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM source_control_integration.webhook_inbox t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('source_control_integration.webhook_inbox', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.application_deployments WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.application_deployments t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.application_deployments', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.builds WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.builds t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.builds', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.deployment_runs WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.deployment_runs t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.deployment_runs', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_strategies.rollout_executions WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_strategies.rollout_executions t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_strategies.rollout_executions', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM environment_management.app_env_states WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM environment_management.app_env_states t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('environment_management.app_env_states', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM environment_management.environments WHERE tenant_ref = p_tenant_id LIMIT v_limit
    )
    DELETE FROM environment_management.environments t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('environment_management.environments', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM image_security.registries WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM image_security.registries t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('image_security.registries', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.terraform_workspaces WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.terraform_workspaces t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.terraform_workspaces', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM policy_as_code.policies WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM policy_as_code.policies t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('policy_as_code.policies', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.app_traffic_policies WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.app_traffic_policies t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.app_traffic_policies', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.egress_gateways WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.egress_gateways t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.egress_gateways', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.gateway_servers WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.gateway_servers t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.gateway_servers', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.virtual_service_routes WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.virtual_service_routes t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.virtual_service_routes', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.service_entries WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.service_entries t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.service_entries', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.destination_rule_subsets WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.destination_rule_subsets t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.destination_rule_subsets', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM service_catalog.domain_dns_records WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM service_catalog.domain_dns_records t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('service_catalog.domain_dns_records', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM service_templates.template_lineage WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM service_templates.template_lineage t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('service_templates.template_lineage', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM slo_management.slo_definitions WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM slo_management.slo_definitions t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('slo_management.slo_definitions', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM source_control_integration.repositories WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM source_control_integration.repositories t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('source_control_integration.repositories', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.applications WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_orchestrator.applications t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_orchestrator.applications', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM deployment_strategies.rollout_plans WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM deployment_strategies.rollout_plans t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('deployment_strategies.rollout_plans', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.infrastructure_environments WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.infrastructure_environments t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.infrastructure_environments', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.gateways WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.gateways t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.gateways', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.virtual_services WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.virtual_services t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.virtual_services', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    IF p_tenant_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        WITH doomed AS (
            SELECT ctid FROM routing.destination_rules WHERE tenant_id = p_tenant_id::uuid LIMIT v_limit
        )
        DELETE FROM routing.destination_rules t USING doomed d WHERE t.ctid = d.ctid;
        GET DIAGNOSTICS v_deleted = ROW_COUNT;
        IF v_deleted > 0 THEN
            v_counts := v_counts || jsonb_build_object('routing.destination_rules', v_deleted);
        END IF;
        IF v_deleted >= v_limit THEN
            v_has_more := true;
        END IF;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM service_catalog.app_domains WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM service_catalog.app_domains t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('service_catalog.app_domains', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM service_templates.service_templates WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM service_templates.service_templates t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('service_templates.service_templates', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.cloud_connections WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.cloud_connections t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.cloud_connections', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;
    WITH doomed AS (
        SELECT ctid FROM infrastructure_as_code.infrastructure_projects WHERE tenant_id = p_tenant_id LIMIT v_limit
    )
    DELETE FROM infrastructure_as_code.infrastructure_projects t USING doomed d WHERE t.ctid = d.ctid;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;
    IF v_deleted > 0 THEN
        v_counts := v_counts || jsonb_build_object('infrastructure_as_code.infrastructure_projects', v_deleted);
    END IF;
    IF v_deleted >= v_limit THEN
        v_has_more := true;
    END IF;

    v_status := CASE WHEN v_has_more THEN 'STARTED' ELSE 'COMPLETED' END;
    INSERT INTO platform.tenant_offboarding_events (tenant_id, status, deleted_rows, completed_at)
    VALUES (
        p_tenant_id,
        v_status,
        v_counts,
        CASE WHEN v_status = 'COMPLETED' THEN NOW() ELSE NULL END
    );

    RETURN v_status;
END;
$$;

REVOKE ALL ON FUNCTION platform.offboard_tenant(TEXT, INT) FROM PUBLIC;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        GRANT EXECUTE ON FUNCTION platform.offboard_tenant(TEXT, INT) TO svc_platform_worker;
    END IF;
END $$;
