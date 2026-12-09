-- migration:      20261209140000
-- description:    create service_templates schema, tenant_ref projection, RLS policies, triggers, and tables per DC-17..DC-74
-- author:         platform-core
-- date:           2026-12-09T14:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- lock_impact:    CREATE SCHEMA, ROLE, FUNCTION, TRIGGER, and TABLE (new relations only; zero contention on existing tables)
-- replica_impact: negligible (empty schema and tables DDL only)
-- backfill:       none
-- compatibility:  backward and forward compatible with app versions N and N-1
-- reason:         durable PostgreSQL backing with strict tenant isolation, active-tenant guard, JSONB/trim checks, and immutable outbox
-- entity:         service_templates.*
-- contract_rev:   2.0
-- lock_timeout:   3s
-- reviewers:      @platform-core, @platform-security
-- recipe:         ROLE | SCHEMA | PROJECTION | TABLE | CHECK | RESTRICT FK | FORCE RLS | TRIGGER | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_service_templates') THEN
        CREATE ROLE svc_service_templates NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
END
$$;

CREATE SCHEMA IF NOT EXISTS service_templates;

REVOKE ALL ON SCHEMA service_templates FROM PUBLIC;
GRANT USAGE ON SCHEMA service_templates TO svc_service_templates;

CREATE TABLE IF NOT EXISTS service_templates.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT st_tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT st_tenant_ref_id_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT st_tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);

COMMENT ON TABLE service_templates.tenant_ref IS 'Local tenant status projection enforcing active-tenant referential integrity (DC-71).';
COMMENT ON COLUMN service_templates.tenant_ref.tenant_id IS 'Tenant identifier synchronized from identity/tenancy authority.';

CREATE TABLE IF NOT EXISTS service_templates.service_templates (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    template_id VARCHAR(128) NOT NULL,
    name VARCHAR(128) NOT NULL,
    runtime VARCHAR(64) NOT NULL,
    variant VARCHAR(32) NOT NULL,
    semver VARCHAR(64) NOT NULL,
    commit_sha VARCHAR(64) NOT NULL,
    tag_signature TEXT NOT NULL,
    signed_by_key_id VARCHAR(128) NOT NULL,
    reviewed_by_platform BOOLEAN NOT NULL DEFAULT FALSE,
    reviewed_by_security BOOLEAN NOT NULL DEFAULT FALSE,
    owner_group VARCHAR(128) NOT NULL,
    repo_url TEXT NOT NULL,
    policy_sha VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'DRAFT',
    spec_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT st_templates_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT st_templates_tenant_fk FOREIGN KEY (tenant_id) REFERENCES service_templates.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT st_templates_public_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT st_templates_family_ver_uk UNIQUE (tenant_id, template_id, semver),
    CONSTRAINT st_templates_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT st_templates_pub_ck CHECK (public_id <> '' AND public_id = btrim(public_id)),
    CONSTRAINT st_templates_tpl_id_ck CHECK (template_id <> '' AND template_id = btrim(template_id)),
    CONSTRAINT st_templates_name_ck CHECK (name <> '' AND name = btrim(name)),
    CONSTRAINT st_templates_runtime_ck CHECK (runtime <> '' AND runtime = btrim(runtime)),
    CONSTRAINT st_templates_owner_ck CHECK (owner_group <> '' AND owner_group = btrim(owner_group)),
    CONSTRAINT st_templates_repo_ck CHECK (repo_url <> '' AND repo_url = btrim(repo_url)),
    CONSTRAINT st_templates_pol_ck CHECK (policy_sha <> '' AND policy_sha = btrim(policy_sha)),
    CONSTRAINT st_templates_sig_ck CHECK (tag_signature <> '' AND signed_by_key_id <> '' AND signed_by_key_id = btrim(signed_by_key_id)),
    CONSTRAINT st_templates_variant_ck CHECK (variant IN ('STATELESS', 'WORKER', 'BATCH', 'STATEFUL')),
    CONSTRAINT st_templates_semver_ck CHECK (semver ~ '^v[0-9]+\.[0-9]+\.[0-9]+$'),
    CONSTRAINT st_templates_sha_ck CHECK (commit_sha <> '' AND commit_sha = btrim(commit_sha)),
    CONSTRAINT st_templates_status_ck CHECK (status IN ('DRAFT', 'ACTIVE', 'DEPRECATED', 'YANKED')),
    CONSTRAINT st_templates_spec_json_ck CHECK (jsonb_typeof(spec_json) = 'object')
);

COMMENT ON TABLE service_templates.service_templates IS 'Published and draft golden path template versions.';
COMMENT ON COLUMN service_templates.service_templates.spec_json IS 'Typed JSON object holding template files, parameter schema, fixtures, and Golden Path evidence.';

CREATE TABLE IF NOT EXISTS service_templates.template_instantiations (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    idempotency_key VARCHAR(128) NOT NULL,
    template_version_id VARCHAR(128) NOT NULL,
    template_id VARCHAR(128) NOT NULL,
    template_semver VARCHAR(64) NOT NULL,
    template_sha VARCHAR(64) NOT NULL,
    service_name VARCHAR(63) NOT NULL,
    namespace VARCHAR(63) NOT NULL,
    owner_group VARCHAR(128) NOT NULL,
    requested_by VARCHAR(128) NOT NULL,
    cost_center VARCHAR(128) NOT NULL,
    repo_url TEXT NOT NULL DEFAULT '',
    initial_commit_sha VARCHAR(64) NOT NULL DEFAULT '',
    workload_request_id VARCHAR(128) NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'PENDING',
    failure_reason TEXT NOT NULL DEFAULT '',
    answers_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT st_instantiations_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT st_instantiations_tenant_fk FOREIGN KEY (tenant_id) REFERENCES service_templates.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT st_instantiations_public_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT st_instantiations_idemp_uk UNIQUE (tenant_id, idempotency_key),
    CONSTRAINT st_instantiations_service_uk UNIQUE (tenant_id, service_name),
    CONSTRAINT st_instantiations_tpl_fk FOREIGN KEY (tenant_id, template_version_id) REFERENCES service_templates.service_templates(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT st_instantiations_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT st_instantiations_pub_ck CHECK (public_id <> '' AND public_id = btrim(public_id)),
    CONSTRAINT st_instantiations_idemp_ck CHECK (idempotency_key <> '' AND idempotency_key = btrim(idempotency_key)),
    CONSTRAINT st_instantiations_ns_ck CHECK (namespace <> '' AND namespace = btrim(namespace)),
    CONSTRAINT st_instantiations_owner_ck CHECK (owner_group <> '' AND owner_group = btrim(owner_group)),
    CONSTRAINT st_instantiations_cost_ck CHECK (cost_center <> '' AND cost_center = btrim(cost_center)),
    CONSTRAINT st_instantiations_dns_ck CHECK (service_name ~ '^[a-z0-9]([a-z0-9\-]{0,61}[a-z0-9])?$'),
    CONSTRAINT st_instantiations_req_by_ck CHECK (requested_by <> '' AND requested_by = btrim(requested_by)),
    CONSTRAINT st_instantiations_status_ck CHECK (status IN ('PENDING', 'VALIDATED', 'RENDERED', 'VERIFIED', 'REPO_CREATED', 'WORKLOAD_SUBMITTED', 'SCAFFOLDED', 'FIRST_DEPLOY_READY', 'PENDING_ARCHIVE', 'ABORTED')),
    CONSTRAINT st_instantiations_answers_json_ck CHECK (jsonb_typeof(answers_json) = 'array')
);

COMMENT ON TABLE service_templates.template_instantiations IS 'Idempotent scaffold instantiation ledger tracking state from PENDING to FIRST_DEPLOY_READY or PENDING_ARCHIVE.';
COMMENT ON COLUMN service_templates.template_instantiations.answers_json IS 'Typed JSON array of parameter key/value pairs.';

CREATE TABLE IF NOT EXISTS service_templates.template_lineage (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    service_name VARCHAR(63) NOT NULL,
    namespace VARCHAR(63) NOT NULL,
    owner_group VARCHAR(128) NOT NULL,
    template_id VARCHAR(128) NOT NULL,
    template_version_id VARCHAR(128) NOT NULL,
    template_version VARCHAR(64) NOT NULL,
    template_commit_sha VARCHAR(64) NOT NULL,
    generator_version VARCHAR(64) NOT NULL,
    parameters_digest VARCHAR(128) NOT NULL,
    repo_url TEXT NOT NULL,
    base_branch VARCHAR(128) NOT NULL DEFAULT 'platform/template-base',
    off_path BOOLEAN NOT NULL DEFAULT FALSE,
    conflict_streak INT NOT NULL DEFAULT 0,
    answers_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    scaffolded_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT st_lineage_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT st_lineage_tenant_fk FOREIGN KEY (tenant_id) REFERENCES service_templates.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT st_lineage_public_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT st_lineage_service_uk UNIQUE (tenant_id, service_name),
    CONSTRAINT st_lineage_tpl_fk FOREIGN KEY (tenant_id, template_version_id) REFERENCES service_templates.service_templates(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT st_lineage_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT st_lineage_pub_ck CHECK (public_id <> '' AND public_id = btrim(public_id)),
    CONSTRAINT st_lineage_svc_ck CHECK (service_name <> '' AND service_name = btrim(service_name)),
    CONSTRAINT st_lineage_repo_ck CHECK (repo_url <> '' AND repo_url = btrim(repo_url)),
    CONSTRAINT st_lineage_branch_ck CHECK (base_branch <> '' AND base_branch = btrim(base_branch)),
    CONSTRAINT st_lineage_sha_ck CHECK (template_commit_sha <> '' AND template_commit_sha = btrim(template_commit_sha)),
    CONSTRAINT st_lineage_digest_ck CHECK (parameters_digest ~ '^sha256:[a-f0-9]{64}$'),
    CONSTRAINT st_lineage_streak_ck CHECK (conflict_streak >= 0),
    CONSTRAINT st_lineage_answers_json_ck CHECK (jsonb_typeof(answers_json) = 'array')
);

COMMENT ON TABLE service_templates.template_lineage IS 'Service-to-template provenance ledger storing template version, SHA, and parameter digest.';
COMMENT ON COLUMN service_templates.template_lineage.parameters_digest IS 'SHA256 digest of sorted scaffold answer pairs.';

CREATE TABLE IF NOT EXISTS service_templates.template_upgrade_prs (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    lineage_id VARCHAR(128) NOT NULL,
    service_name VARCHAR(63) NOT NULL,
    from_version VARCHAR(64) NOT NULL,
    to_version VARCHAR(64) NOT NULL,
    upgrade_class VARCHAR(32) NOT NULL,
    sla_deadline TIMESTAMPTZ NOT NULL,
    pr_url TEXT NOT NULL DEFAULT '',
    branch_name VARCHAR(128) NOT NULL,
    has_conflicts BOOLEAN NOT NULL DEFAULT FALSE,
    conflict_files_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    ci_passed BOOLEAN NOT NULL DEFAULT FALSE,
    policy_passed BOOLEAN NOT NULL DEFAULT FALSE,
    status VARCHAR(32) NOT NULL DEFAULT 'PENDING',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT st_upgrades_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT st_upgrades_tenant_fk FOREIGN KEY (tenant_id) REFERENCES service_templates.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT st_upgrades_public_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT st_upgrades_lineage_fk FOREIGN KEY (tenant_id, lineage_id) REFERENCES service_templates.template_lineage(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT st_upgrades_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT st_upgrades_pub_ck CHECK (public_id <> '' AND public_id = btrim(public_id)),
    CONSTRAINT st_upgrades_branch_ck CHECK (branch_name <> '' AND branch_name = btrim(branch_name)),
    CONSTRAINT st_upgrades_class_ck CHECK (upgrade_class IN ('ROUTINE', 'SECURITY', 'POLICY_DRIVEN')),
    CONSTRAINT st_upgrades_status_ck CHECK (status IN ('PENDING', 'PR_OPEN', 'NEEDS_MANUAL_RESOLUTION', 'CHECKS_PASSED', 'CHECKS_BLOCKED', 'MERGED', 'OFF_PATH')),
    CONSTRAINT st_upgrades_conflicts_json_ck CHECK (jsonb_typeof(conflict_files_json) = 'array')
);

COMMENT ON TABLE service_templates.template_upgrade_prs IS 'Three-way merge upgrade pull requests tracked against routine, security, and policy SLAs.';
COMMENT ON COLUMN service_templates.template_upgrade_prs.conflict_files_json IS 'JSON array of file paths requiring manual conflict resolution.';

CREATE TABLE IF NOT EXISTS service_templates.template_outbox_events (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    aggregate_type VARCHAR(128) NOT NULL,
    aggregate_id VARCHAR(128) NOT NULL,
    aggregate_version BIGINT NOT NULL DEFAULT 1,
    event_type VARCHAR(255) NOT NULL,
    schema_version VARCHAR(32) NOT NULL DEFAULT 'v1',
    payload_json JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ NULL,
    CONSTRAINT st_outbox_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT st_outbox_tenant_fk FOREIGN KEY (tenant_id) REFERENCES service_templates.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT st_outbox_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT st_outbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT st_outbox_agg_ck CHECK (aggregate_id <> '' AND aggregate_id = btrim(aggregate_id)),
    CONSTRAINT st_outbox_evt_ck CHECK (event_type <> '' AND event_type = btrim(event_type)),
    CONSTRAINT st_outbox_payload_json_ck CHECK (jsonb_typeof(payload_json) = 'object')
);

COMMENT ON TABLE service_templates.template_outbox_events IS 'Append-only transactional outbox ledger for service-templates domain events.';
COMMENT ON COLUMN service_templates.template_outbox_events.published_at IS 'Timestamp when relay marked event published; set once.';

CREATE INDEX IF NOT EXISTS idx_st_templates_status ON service_templates.service_templates (tenant_id, status);
CREATE INDEX IF NOT EXISTS idx_st_instantiations_status ON service_templates.template_instantiations (tenant_id, status);
CREATE INDEX IF NOT EXISTS idx_st_instantiations_tpl_fk ON service_templates.template_instantiations (tenant_id, template_version_id);
CREATE INDEX IF NOT EXISTS idx_st_lineage_template ON service_templates.template_lineage (tenant_id, template_id, template_version);
CREATE INDEX IF NOT EXISTS idx_st_lineage_tpl_fk ON service_templates.template_lineage (tenant_id, template_version_id);
CREATE INDEX IF NOT EXISTS idx_st_upgrades_status ON service_templates.template_upgrade_prs (tenant_id, status);
CREATE INDEX IF NOT EXISTS idx_st_upgrades_lineage_fk ON service_templates.template_upgrade_prs (tenant_id, lineage_id);
CREATE INDEX IF NOT EXISTS idx_st_outbox_unpub ON service_templates.template_outbox_events (occurred_at) WHERE published_at IS NULL;

CREATE OR REPLACE FUNCTION service_templates.st_require_active_tenant()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    t_status TEXT;
BEGIN
    SELECT status INTO t_status FROM service_templates.tenant_ref WHERE tenant_id = NEW.tenant_id;
    IF t_status IS NULL OR t_status <> 'ACTIVE' THEN
        RAISE EXCEPTION 'tenant % is not ACTIVE in service_templates.tenant_ref (status=%)', NEW.tenant_id, COALESCE(t_status, 'MISSING');
    END IF;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION service_templates.st_bump_version_and_updated_at()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.version IS NOT DISTINCT FROM OLD.version THEN
        NEW.version := OLD.version + 1;
    ELSIF NEW.version <> OLD.version + 1 THEN
        RAISE EXCEPTION 'optimistic version conflict: expected %, got %', OLD.version + 1, NEW.version;
    END IF;
    NEW.updated_at := NOW();
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION service_templates.st_guard_outbox_immutable()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'service_templates.template_outbox_events is append-only; DELETE is forbidden';
    END IF;
    IF OLD.published_at IS NOT NULL THEN
        RAISE EXCEPTION 'outbox event % already published and immutable', OLD.id;
    END IF;
    IF NEW.published_at IS NULL
        OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
        OR NEW.id IS DISTINCT FROM OLD.id
        OR NEW.aggregate_type IS DISTINCT FROM OLD.aggregate_type
        OR NEW.aggregate_id IS DISTINCT FROM OLD.aggregate_id
        OR NEW.aggregate_version IS DISTINCT FROM OLD.aggregate_version
        OR NEW.event_type IS DISTINCT FROM OLD.event_type
        OR NEW.schema_version IS DISTINCT FROM OLD.schema_version
        OR NEW.payload_json IS DISTINCT FROM OLD.payload_json
        OR NEW.occurred_at IS DISTINCT FROM OLD.occurred_at THEN
        RAISE EXCEPTION 'only published_at may be set once on service_templates.template_outbox_events';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS st_require_active_tenant_tg ON service_templates.service_templates;
CREATE TRIGGER st_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON service_templates.service_templates
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_require_active_tenant();

DROP TRIGGER IF EXISTS st_require_active_tenant_tg ON service_templates.template_instantiations;
CREATE TRIGGER st_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON service_templates.template_instantiations
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_require_active_tenant();

DROP TRIGGER IF EXISTS st_require_active_tenant_tg ON service_templates.template_lineage;
CREATE TRIGGER st_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON service_templates.template_lineage
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_require_active_tenant();

DROP TRIGGER IF EXISTS st_require_active_tenant_tg ON service_templates.template_upgrade_prs;
CREATE TRIGGER st_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON service_templates.template_upgrade_prs
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_require_active_tenant();

DROP TRIGGER IF EXISTS st_require_active_tenant_tg ON service_templates.template_outbox_events;
CREATE TRIGGER st_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON service_templates.template_outbox_events
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_require_active_tenant();

DROP TRIGGER IF EXISTS st_tenant_ref_ver_tg ON service_templates.tenant_ref;
CREATE TRIGGER st_tenant_ref_ver_tg
    BEFORE UPDATE ON service_templates.tenant_ref
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_bump_version_and_updated_at();

DROP TRIGGER IF EXISTS st_templates_ver_tg ON service_templates.service_templates;
CREATE TRIGGER st_templates_ver_tg
    BEFORE UPDATE ON service_templates.service_templates
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_bump_version_and_updated_at();

DROP TRIGGER IF EXISTS st_instantiations_ver_tg ON service_templates.template_instantiations;
CREATE TRIGGER st_instantiations_ver_tg
    BEFORE UPDATE ON service_templates.template_instantiations
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_bump_version_and_updated_at();

DROP TRIGGER IF EXISTS st_lineage_ver_tg ON service_templates.template_lineage;
CREATE TRIGGER st_lineage_ver_tg
    BEFORE UPDATE ON service_templates.template_lineage
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_bump_version_and_updated_at();

DROP TRIGGER IF EXISTS st_upgrades_ver_tg ON service_templates.template_upgrade_prs;
CREATE TRIGGER st_upgrades_ver_tg
    BEFORE UPDATE ON service_templates.template_upgrade_prs
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_bump_version_and_updated_at();

DROP TRIGGER IF EXISTS st_outbox_immutable_tg ON service_templates.template_outbox_events;
CREATE TRIGGER st_outbox_immutable_tg
    BEFORE UPDATE OR DELETE ON service_templates.template_outbox_events
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_guard_outbox_immutable();

ALTER TABLE service_templates.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_templates.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS st_tenant_ref_tenant_isolation ON service_templates.tenant_ref;
CREATE POLICY st_tenant_ref_tenant_isolation ON service_templates.tenant_ref
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE service_templates.service_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_templates.service_templates FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS st_templates_tenant_isolation ON service_templates.service_templates;
CREATE POLICY st_templates_tenant_isolation ON service_templates.service_templates
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE service_templates.template_instantiations ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_templates.template_instantiations FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS st_instantiations_tenant_isolation ON service_templates.template_instantiations;
CREATE POLICY st_instantiations_tenant_isolation ON service_templates.template_instantiations
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE service_templates.template_lineage ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_templates.template_lineage FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS st_lineage_tenant_isolation ON service_templates.template_lineage;
CREATE POLICY st_lineage_tenant_isolation ON service_templates.template_lineage
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE service_templates.template_upgrade_prs ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_templates.template_upgrade_prs FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS st_upgrades_tenant_isolation ON service_templates.template_upgrade_prs;
CREATE POLICY st_upgrades_tenant_isolation ON service_templates.template_upgrade_prs
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE service_templates.template_outbox_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_templates.template_outbox_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS st_outbox_tenant_isolation ON service_templates.template_outbox_events;
CREATE POLICY st_outbox_tenant_isolation ON service_templates.template_outbox_events
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

REVOKE ALL ON ALL TABLES IN SCHEMA service_templates FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON service_templates.tenant_ref TO svc_service_templates;
GRANT SELECT, INSERT, UPDATE ON service_templates.service_templates TO svc_service_templates;
GRANT SELECT, INSERT, UPDATE ON service_templates.template_instantiations TO svc_service_templates;
GRANT SELECT, INSERT, UPDATE ON service_templates.template_lineage TO svc_service_templates;
GRANT SELECT, INSERT, UPDATE ON service_templates.template_upgrade_prs TO svc_service_templates;
GRANT SELECT, INSERT ON service_templates.template_outbox_events TO svc_service_templates;
GRANT UPDATE (published_at) ON service_templates.template_outbox_events TO svc_service_templates;
