-- migration:      20261214120000
-- description:    create source_control_integration schema, roles, tenant_ref, connections, repositories, ci_bindings, ci_runs, operation_ledger, external_id_map, webhook_inbox, source_control_outbox, triggers and RLS
-- author:         platform-core
-- date:           2026-12-14T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE SCHEMA and new tables only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         SCHEMA | ROLE | TABLE | INDEX | TRIGGER | FORCE RLS | FUNCTION | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE SCHEMA IF NOT EXISTS source_control_integration;
REVOKE ALL ON SCHEMA source_control_integration FROM PUBLIC;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_source_control_integration') THEN
        CREATE ROLE svc_source_control_integration NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_source_control_integration_relay') THEN
        CREATE ROLE svc_source_control_integration_relay NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
END $$;

GRANT USAGE ON SCHEMA source_control_integration TO svc_source_control_integration, svc_source_control_integration_relay;

CREATE OR REPLACE FUNCTION source_control_integration.reject_mutation()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
    RAISE EXCEPTION 'source_control_integration: % on % is rejected', TG_OP, TG_TABLE_NAME
        USING ERRCODE = 'P0001';
END
$fn$;

CREATE TABLE IF NOT EXISTS source_control_integration.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED'))
);

CREATE TABLE IF NOT EXISTS source_control_integration.connections (
    id UUID NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    provider VARCHAR(64) NOT NULL,
    name VARCHAR(128) NOT NULL,
    base_url TEXT NOT NULL,
    auth_scheme VARCHAR(32) NOT NULL,
    credential_refs JSONB NOT NULL,
    ca_bundle_ref VARCHAR(255) NOT NULL DEFAULT '',
    scopes JSONB NOT NULL DEFAULT '[]'::jsonb,
    state VARCHAR(32) NOT NULL,
    state_reason TEXT NOT NULL DEFAULT '',
    origin VARCHAR(32) NOT NULL DEFAULT 'api',
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT connections_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT connections_public_id_uk UNIQUE (public_id),
    CONSTRAINT connections_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT connections_public_id_ck CHECK (public_id ~ '^scn_[0-9a-f]{32}$'),
    CONSTRAINT connections_provider_ck CHECK (provider <> '' AND provider = lower(btrim(provider))),
    CONSTRAINT connections_name_ck CHECK (name <> '' AND name = btrim(name)),
    CONSTRAINT connections_base_url_ck CHECK (base_url <> '' AND base_url = btrim(base_url)),
    CONSTRAINT connections_auth_scheme_ck CHECK (auth_scheme IN ('token', 'app', 'oauth')),
    CONSTRAINT connections_credential_refs_ck CHECK (jsonb_typeof(credential_refs) = 'object'),
    CONSTRAINT connections_scopes_ck CHECK (jsonb_typeof(scopes) = 'array'),
    CONSTRAINT connections_state_ck CHECK (state IN ('ACTIVE', 'DEGRADED', 'SUSPENDED', 'REVOKED')),
    CONSTRAINT connections_version_ck CHECK (version >= 1),
    CONSTRAINT connections_tenant_fk FOREIGN KEY (tenant_id)
        REFERENCES source_control_integration.tenant_ref (tenant_id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX IF NOT EXISTS connections_tenant_name_uk
    ON source_control_integration.connections (tenant_id, name)
    WHERE deleted_at IS NULL AND state <> 'REVOKED';

CREATE INDEX IF NOT EXISTS idx_sci_connections_tenant_pub
    ON source_control_integration.connections (tenant_id, public_id)
    WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS source_control_integration.repositories (
    id UUID NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    connection_id UUID NOT NULL,
    connection_public_id VARCHAR(128) NOT NULL,
    owner VARCHAR(128) NOT NULL,
    name VARCHAR(128) NOT NULL,
    default_branch VARCHAR(255) NOT NULL DEFAULT '',
    service_ref VARCHAR(128) NOT NULL DEFAULT '',
    purposes JSONB NOT NULL DEFAULT '[]'::jsonb,
    branch_policy VARCHAR(32) NOT NULL,
    protected_branches JSONB NOT NULL DEFAULT '[]'::jsonb,
    state VARCHAR(32) NOT NULL,
    state_reason TEXT NOT NULL DEFAULT '',
    webhook_id VARCHAR(128) NOT NULL DEFAULT '',
    webhook_secret_ref VARCHAR(255) NOT NULL DEFAULT '',
    prev_secret_ref VARCHAR(255) NOT NULL DEFAULT '',
    secret_rotated_at TIMESTAMPTZ,
    secret_generation INTEGER NOT NULL DEFAULT 0,
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT repositories_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT repositories_public_id_uk UNIQUE (public_id),
    CONSTRAINT repositories_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT repositories_public_id_ck CHECK (public_id ~ '^scr_[0-9a-f]{32}$'),
    CONSTRAINT repositories_owner_ck CHECK (owner <> '' AND owner = btrim(owner)),
    CONSTRAINT repositories_name_ck CHECK (name <> '' AND name = btrim(name)),
    CONSTRAINT repositories_default_branch_ck CHECK (default_branch = btrim(default_branch)),
    CONSTRAINT repositories_purposes_ck CHECK (jsonb_typeof(purposes) = 'array'),
    CONSTRAINT repositories_branch_policy_ck CHECK (branch_policy IN ('pr-only', 'direct-allowed')),
    CONSTRAINT repositories_protected_branches_ck CHECK (jsonb_typeof(protected_branches) = 'array'),
    CONSTRAINT repositories_state_ck CHECK (state IN ('ACTIVE', 'DEGRADED', 'REMOVED')),
    CONSTRAINT repositories_secret_gen_ck CHECK (secret_generation >= 0),
    CONSTRAINT repositories_version_ck CHECK (version >= 1),
    CONSTRAINT repositories_connection_fk FOREIGN KEY (tenant_id, connection_id)
        REFERENCES source_control_integration.connections (tenant_id, id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX IF NOT EXISTS repositories_active_fullname_uk
    ON source_control_integration.repositories (tenant_id, connection_id, owner, name)
    WHERE deleted_at IS NULL AND state <> 'REMOVED';

CREATE INDEX IF NOT EXISTS idx_sci_repositories_service_ref
    ON source_control_integration.repositories (tenant_id, service_ref, public_id)
    WHERE deleted_at IS NULL AND state <> 'REMOVED';

CREATE TABLE IF NOT EXISTS source_control_integration.ci_bindings (
    id UUID NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    repository_id UUID NOT NULL,
    repository_public_id VARCHAR(128) NOT NULL,
    ci_system VARCHAR(64) NOT NULL,
    pipeline_ref VARCHAR(255) NOT NULL,
    endpoint TEXT NOT NULL DEFAULT '',
    credential_ref VARCHAR(255) NOT NULL DEFAULT '',
    default_ref VARCHAR(255) NOT NULL DEFAULT '',
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT ci_bindings_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT ci_bindings_public_id_uk UNIQUE (public_id),
    CONSTRAINT ci_bindings_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT ci_bindings_public_id_ck CHECK (public_id ~ '^scb_[0-9a-f]{32}$'),
    CONSTRAINT ci_bindings_system_ck CHECK (ci_system <> '' AND ci_system = lower(btrim(ci_system))),
    CONSTRAINT ci_bindings_pipeline_ck CHECK (pipeline_ref <> '' AND pipeline_ref = btrim(pipeline_ref)),
    CONSTRAINT ci_bindings_version_ck CHECK (version >= 1),
    CONSTRAINT ci_bindings_repo_fk FOREIGN KEY (tenant_id, repository_id)
        REFERENCES source_control_integration.repositories (tenant_id, id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX IF NOT EXISTS ci_bindings_natural_uk
    ON source_control_integration.ci_bindings (tenant_id, repository_id, ci_system, pipeline_ref)
    WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS source_control_integration.ci_runs (
    id UUID NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    binding_id UUID NOT NULL,
    binding_public_id VARCHAR(128) NOT NULL,
    repository_id UUID NOT NULL,
    repository_public_id VARCHAR(128) NOT NULL,
    ref VARCHAR(255) NOT NULL,
    commit_sha VARCHAR(64) NOT NULL,
    idempotency_key VARCHAR(128) NOT NULL,
    provider_run_id VARCHAR(128) NOT NULL DEFAULT '',
    url TEXT NOT NULL DEFAULT '',
    state VARCHAR(32) NOT NULL,
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT ci_runs_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT ci_runs_public_id_uk UNIQUE (public_id),
    CONSTRAINT ci_runs_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT ci_runs_public_id_ck CHECK (public_id ~ '^scx_[0-9a-f]{32}$'),
    CONSTRAINT ci_runs_sha_ck CHECK (commit_sha ~ '^[0-9a-f]{7,64}$'),
    CONSTRAINT ci_runs_state_ck CHECK (state IN ('QUEUED', 'RUNNING', 'SUCCEEDED', 'FAILED', 'CANCELLED')),
    CONSTRAINT ci_runs_finished_ck CHECK ((state IN ('SUCCEEDED', 'FAILED', 'CANCELLED')) = (finished_at IS NOT NULL)),
    CONSTRAINT ci_runs_version_ck CHECK (version >= 1),
    CONSTRAINT ci_runs_binding_fk FOREIGN KEY (tenant_id, binding_id)
        REFERENCES source_control_integration.ci_bindings (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT ci_runs_repo_fk FOREIGN KEY (tenant_id, repository_id)
        REFERENCES source_control_integration.repositories (tenant_id, id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX IF NOT EXISTS ci_runs_key_uk
    ON source_control_integration.ci_runs (tenant_id, binding_id, idempotency_key)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_sci_ci_runs_open
    ON source_control_integration.ci_runs (updated_at, public_id)
    WHERE state IN ('QUEUED', 'RUNNING') AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS source_control_integration.operation_ledger (
    id UUID NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    op_key VARCHAR(255) NOT NULL,
    integration_id VARCHAR(128) NOT NULL,
    ordinal INTEGER NOT NULL,
    params_digest VARCHAR(64) NOT NULL,
    state VARCHAR(16) NOT NULL,
    branch VARCHAR(255) NOT NULL DEFAULT '',
    commit_sha VARCHAR(64) NOT NULL DEFAULT '',
    result_url TEXT NOT NULL DEFAULT '',
    direct BOOLEAN NOT NULL DEFAULT FALSE,
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT operation_ledger_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT operation_ledger_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT operation_ledger_key_ck CHECK (op_key <> '' AND op_key = btrim(op_key)),
    CONSTRAINT operation_ledger_ordinal_ck CHECK (ordinal >= 1),
    CONSTRAINT operation_ledger_digest_ck CHECK (params_digest ~ '^[0-9a-f]{64}$'),
    CONSTRAINT operation_ledger_state_ck CHECK (state IN ('PENDING', 'DONE', 'requested', 'pending_confirmation', 'confirmed', 'failed', 'reversed')),
    CONSTRAINT operation_ledger_version_ck CHECK (version >= 1),
    CONSTRAINT operation_ledger_tenant_fk FOREIGN KEY (tenant_id)
        REFERENCES source_control_integration.tenant_ref (tenant_id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX IF NOT EXISTS operation_ledger_key_uk
    ON source_control_integration.operation_ledger (tenant_id, op_key)
    WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS source_control_integration.external_id_map (
    id UUID NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    owner_kind VARCHAR(64) NOT NULL,
    owner_id VARCHAR(128) NOT NULL,
    system_id VARCHAR(128) NOT NULL,
    kind VARCHAR(64) NOT NULL,
    external_id VARCHAR(255) NOT NULL,
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT external_id_map_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT external_id_map_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT external_id_map_kind_ck CHECK (kind <> '' AND kind = btrim(kind)),
    CONSTRAINT external_id_map_ext_ck CHECK (external_id <> '' AND external_id = btrim(external_id)),
    CONSTRAINT external_id_map_version_ck CHECK (version >= 1),
    CONSTRAINT external_id_map_tenant_fk FOREIGN KEY (tenant_id)
        REFERENCES source_control_integration.tenant_ref (tenant_id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX IF NOT EXISTS external_id_map_key_uk
    ON source_control_integration.external_id_map (tenant_id, system_id, kind, external_id)
    WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS external_id_map_owner_uk
    ON source_control_integration.external_id_map (tenant_id, owner_id, system_id, kind)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_sci_external_id_lookup
    ON source_control_integration.external_id_map (kind, external_id)
    WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS source_control_integration.webhook_inbox (
    id UUID NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    connection_public_id VARCHAR(128) NOT NULL,
    repository_public_id VARCHAR(128) NOT NULL,
    delivery_id VARCHAR(128) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    outcome VARCHAR(32) NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    received_at TIMESTAMPTZ NOT NULL,
    processed_at TIMESTAMPTZ,
    attempts INTEGER NOT NULL DEFAULT 0,
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT webhook_inbox_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT webhook_inbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT webhook_inbox_delivery_ck CHECK (delivery_id <> '' AND delivery_id = btrim(delivery_id)),
    CONSTRAINT webhook_inbox_outcome_ck CHECK (outcome IN ('accepted', 'duplicate', 'unknown_event')),
    CONSTRAINT webhook_inbox_attempts_ck CHECK (attempts >= 0),
    CONSTRAINT webhook_inbox_version_ck CHECK (version >= 1),
    CONSTRAINT webhook_inbox_tenant_fk FOREIGN KEY (tenant_id)
        REFERENCES source_control_integration.tenant_ref (tenant_id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX IF NOT EXISTS webhook_inbox_delivery_uk
    ON source_control_integration.webhook_inbox (tenant_id, connection_public_id, delivery_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_sci_webhook_inbox_pending
    ON source_control_integration.webhook_inbox (received_at, id)
    WHERE processed_at IS NULL AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS source_control_integration.source_control_outbox (
    id UUID NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    aggregate_type VARCHAR(128) NOT NULL,
    aggregate_id VARCHAR(255) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    schema_version VARCHAR(32) NOT NULL,
    visibility VARCHAR(16) NOT NULL,
    payload JSONB NOT NULL,
    headers JSONB NOT NULL,
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    occurred_at TIMESTAMPTZ NOT NULL,
    published_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT source_control_outbox_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT source_control_outbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT source_control_outbox_agg_type_ck CHECK (aggregate_type <> '' AND aggregate_type = btrim(aggregate_type)),
    CONSTRAINT source_control_outbox_agg_id_ck CHECK (aggregate_id <> '' AND aggregate_id = btrim(aggregate_id)),
    CONSTRAINT source_control_outbox_type_ck CHECK (event_type ~ '^source-control-integration\.audit\.[a-z0-9_]+\.v[0-9]+$'),
    CONSTRAINT source_control_outbox_schema_ck CHECK (schema_version ~ '^v[0-9]+$'),
    CONSTRAINT source_control_outbox_visibility_ck CHECK (visibility IN ('internal', 'integration')),
    CONSTRAINT source_control_outbox_payload_ck CHECK (jsonb_typeof(payload) = 'object'),
    CONSTRAINT source_control_outbox_headers_ck CHECK (jsonb_typeof(headers) = 'object' AND headers->>'schema_version' = schema_version),
    CONSTRAINT source_control_outbox_tenant_fk FOREIGN KEY (tenant_id)
        REFERENCES source_control_integration.tenant_ref (tenant_id) ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_sci_outbox_unpublished
    ON source_control_integration.source_control_outbox (occurred_at, id)
    WHERE published_at IS NULL AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_sci_outbox_published
    ON source_control_integration.source_control_outbox (published_at)
    WHERE published_at IS NOT NULL AND deleted_at IS NULL;

CREATE OR REPLACE FUNCTION source_control_integration.connections_guard_update()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
    IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR NEW.public_id <> OLD.public_id
       OR NEW.correlation_id <> OLD.correlation_id
       OR NEW.provider <> OLD.provider OR NEW.auth_scheme <> OLD.auth_scheme OR NEW.base_url <> OLD.base_url THEN
        RAISE EXCEPTION 'source_control_integration: immutable connection column cannot change' USING ERRCODE = 'P0001';
    END IF;
    IF OLD.state = 'REVOKED' THEN
        RAISE EXCEPTION 'source_control_integration: REVOKED connection is terminal' USING ERRCODE = 'P0001';
    END IF;
    IF NEW.state <> OLD.state AND NOT (
        (OLD.state = 'ACTIVE' AND NEW.state IN ('DEGRADED', 'SUSPENDED', 'REVOKED'))
        OR (OLD.state = 'DEGRADED' AND NEW.state IN ('ACTIVE', 'SUSPENDED', 'REVOKED'))
        OR (OLD.state = 'SUSPENDED' AND NEW.state IN ('ACTIVE', 'REVOKED'))
    ) THEN
        RAISE EXCEPTION 'source_control_integration: illegal connection transition % -> %', OLD.state, NEW.state USING ERRCODE = 'P0001';
    END IF;
    IF NEW.version <> OLD.version + 1 THEN
        RAISE EXCEPTION 'source_control_integration: optimistic version must increment by 1' USING ERRCODE = 'P0001';
    END IF;
    NEW.updated_at := NOW();
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS connections_guard_update ON source_control_integration.connections;
CREATE TRIGGER connections_guard_update
    BEFORE UPDATE ON source_control_integration.connections
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.connections_guard_update();

CREATE OR REPLACE FUNCTION source_control_integration.repositories_guard_update()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
    IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR NEW.public_id <> OLD.public_id
       OR NEW.correlation_id <> OLD.correlation_id
       OR NEW.connection_id <> OLD.connection_id OR NEW.owner <> OLD.owner OR NEW.name <> OLD.name THEN
        RAISE EXCEPTION 'source_control_integration: immutable repository column cannot change' USING ERRCODE = 'P0001';
    END IF;
    IF OLD.state = 'REMOVED' THEN
        RAISE EXCEPTION 'source_control_integration: REMOVED repository is terminal' USING ERRCODE = 'P0001';
    END IF;
    IF NEW.state <> OLD.state AND NOT (
        (OLD.state = 'ACTIVE' AND NEW.state IN ('DEGRADED', 'REMOVED'))
        OR (OLD.state = 'DEGRADED' AND NEW.state IN ('ACTIVE', 'REMOVED'))
    ) THEN
        RAISE EXCEPTION 'source_control_integration: illegal repository transition % -> %', OLD.state, NEW.state USING ERRCODE = 'P0001';
    END IF;
    IF NEW.version <> OLD.version + 1 THEN
        RAISE EXCEPTION 'source_control_integration: optimistic version must increment by 1' USING ERRCODE = 'P0001';
    END IF;
    NEW.updated_at := NOW();
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS repositories_guard_update ON source_control_integration.repositories;
CREATE TRIGGER repositories_guard_update
    BEFORE UPDATE ON source_control_integration.repositories
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.repositories_guard_update();

CREATE OR REPLACE FUNCTION source_control_integration.ci_runs_guard_update()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
    IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR NEW.public_id <> OLD.public_id
       OR NEW.correlation_id <> OLD.correlation_id
       OR NEW.binding_id <> OLD.binding_id OR NEW.idempotency_key <> OLD.idempotency_key THEN
        RAISE EXCEPTION 'source_control_integration: immutable ci_run column cannot change' USING ERRCODE = 'P0001';
    END IF;
    IF OLD.state IN ('SUCCEEDED', 'FAILED', 'CANCELLED') THEN
        RAISE EXCEPTION 'source_control_integration: terminal ci_run is immutable' USING ERRCODE = 'P0001';
    END IF;
    IF NEW.state <> OLD.state AND NOT (
        (OLD.state = 'QUEUED' AND NEW.state IN ('RUNNING', 'CANCELLED'))
        OR (OLD.state = 'RUNNING' AND NEW.state IN ('SUCCEEDED', 'FAILED', 'CANCELLED'))
    ) THEN
        RAISE EXCEPTION 'source_control_integration: illegal ci_run transition % -> %', OLD.state, NEW.state USING ERRCODE = 'P0001';
    END IF;
    IF NEW.version <> OLD.version + 1 THEN
        RAISE EXCEPTION 'source_control_integration: optimistic version must increment by 1' USING ERRCODE = 'P0001';
    END IF;
    NEW.updated_at := NOW();
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS ci_runs_guard_update ON source_control_integration.ci_runs;
CREATE TRIGGER ci_runs_guard_update
    BEFORE UPDATE ON source_control_integration.ci_runs
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.ci_runs_guard_update();

CREATE OR REPLACE FUNCTION source_control_integration.source_control_outbox_guard_update()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
    IF OLD.published_at IS NOT NULL
       OR NEW.published_at IS NULL
       OR (to_jsonb(NEW) - 'published_at') IS DISTINCT FROM (to_jsonb(OLD) - 'published_at') THEN
        RAISE EXCEPTION 'source_control_integration: outbox allows only a one-time published_at update'
            USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS source_control_outbox_guard_update ON source_control_integration.source_control_outbox;
CREATE TRIGGER source_control_outbox_guard_update
    BEFORE UPDATE ON source_control_integration.source_control_outbox
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.source_control_outbox_guard_update();

CREATE OR REPLACE FUNCTION source_control_integration.source_control_outbox_guard_delete()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
    IF OLD.published_at IS NULL
       OR current_user::text IS DISTINCT FROM (SELECT relowner::regrole::text FROM pg_class WHERE oid = TG_RELID) THEN
        RAISE EXCEPTION 'source_control_integration: outbox allows DELETE only of published rows through prune'
            USING ERRCODE = 'P0001';
    END IF;
    RETURN OLD;
END
$fn$;

DROP TRIGGER IF EXISTS source_control_outbox_no_delete ON source_control_integration.source_control_outbox;
CREATE TRIGGER source_control_outbox_no_delete
    BEFORE DELETE ON source_control_integration.source_control_outbox
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.source_control_outbox_guard_delete();

DROP TRIGGER IF EXISTS source_control_outbox_no_truncate ON source_control_integration.source_control_outbox;
CREATE TRIGGER source_control_outbox_no_truncate
    BEFORE TRUNCATE ON source_control_integration.source_control_outbox
    FOR EACH STATEMENT EXECUTE FUNCTION source_control_integration.reject_mutation();

DROP TRIGGER IF EXISTS connections_no_delete ON source_control_integration.connections;
CREATE TRIGGER connections_no_delete
    BEFORE DELETE ON source_control_integration.connections
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.reject_mutation();

DROP TRIGGER IF EXISTS ci_runs_no_delete ON source_control_integration.ci_runs;
CREATE TRIGGER ci_runs_no_delete
    BEFORE DELETE ON source_control_integration.ci_runs
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.reject_mutation();

CREATE OR REPLACE FUNCTION source_control_integration.source_control_outbox_prune(retention INTERVAL)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
    removed BIGINT;
BEGIN
    IF retention IS NULL OR retention <= INTERVAL '0' THEN
        RAISE EXCEPTION 'source_control_integration: outbox prune requires positive retention' USING ERRCODE = '22023';
    END IF;
    DELETE FROM source_control_integration.source_control_outbox
    WHERE published_at IS NOT NULL AND published_at < NOW() - retention;
    GET DIAGNOSTICS removed = ROW_COUNT;
    RETURN removed;
END
$fn$;

CREATE OR REPLACE FUNCTION source_control_integration.webhook_inbox_prune(before_ts TIMESTAMPTZ)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
    removed BIGINT;
BEGIN
    IF before_ts IS NULL THEN
        RAISE EXCEPTION 'source_control_integration: webhook_inbox_prune requires timestamp' USING ERRCODE = '22023';
    END IF;
    DELETE FROM source_control_integration.webhook_inbox
    WHERE received_at < before_ts;
    GET DIAGNOSTICS removed = ROW_COUNT;
    RETURN removed;
END
$fn$;

ALTER TABLE source_control_integration.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.tenant_ref FORCE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.connections FORCE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.repositories ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.repositories FORCE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.ci_bindings ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.ci_bindings FORCE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.ci_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.ci_runs FORCE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.operation_ledger ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.operation_ledger FORCE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.external_id_map ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.external_id_map FORCE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.webhook_inbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.webhook_inbox FORCE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.source_control_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.source_control_outbox FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS sci_tenant_ref_isolation ON source_control_integration.tenant_ref;
CREATE POLICY sci_tenant_ref_isolation ON source_control_integration.tenant_ref
    FOR ALL TO svc_source_control_integration
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_connections_tenant ON source_control_integration.connections;
CREATE POLICY sci_connections_tenant ON source_control_integration.connections
    FOR ALL TO svc_source_control_integration
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_connections_relay ON source_control_integration.connections;
CREATE POLICY sci_connections_relay ON source_control_integration.connections
    FOR SELECT TO svc_source_control_integration_relay USING (deleted_at IS NULL);

DROP POLICY IF EXISTS sci_repositories_tenant ON source_control_integration.repositories;
CREATE POLICY sci_repositories_tenant ON source_control_integration.repositories
    FOR ALL TO svc_source_control_integration
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_ci_bindings_tenant ON source_control_integration.ci_bindings;
CREATE POLICY sci_ci_bindings_tenant ON source_control_integration.ci_bindings
    FOR ALL TO svc_source_control_integration
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_ci_runs_tenant ON source_control_integration.ci_runs;
CREATE POLICY sci_ci_runs_tenant ON source_control_integration.ci_runs
    FOR ALL TO svc_source_control_integration
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_ci_runs_relay ON source_control_integration.ci_runs;
CREATE POLICY sci_ci_runs_relay ON source_control_integration.ci_runs
    FOR SELECT TO svc_source_control_integration_relay USING (state IN ('QUEUED', 'RUNNING') AND deleted_at IS NULL);

DROP POLICY IF EXISTS sci_op_ledger_tenant ON source_control_integration.operation_ledger;
CREATE POLICY sci_op_ledger_tenant ON source_control_integration.operation_ledger
    FOR ALL TO svc_source_control_integration
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_ext_id_tenant ON source_control_integration.external_id_map;
CREATE POLICY sci_ext_id_tenant ON source_control_integration.external_id_map
    FOR ALL TO svc_source_control_integration
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_ext_id_relay ON source_control_integration.external_id_map;
CREATE POLICY sci_ext_id_relay ON source_control_integration.external_id_map
    FOR SELECT TO svc_source_control_integration_relay USING (deleted_at IS NULL);

DROP POLICY IF EXISTS sci_webhook_inbox_tenant ON source_control_integration.webhook_inbox;
CREATE POLICY sci_webhook_inbox_tenant ON source_control_integration.webhook_inbox
    FOR ALL TO svc_source_control_integration
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_webhook_inbox_relay ON source_control_integration.webhook_inbox;
DROP POLICY IF EXISTS sci_webhook_inbox_relay_select ON source_control_integration.webhook_inbox;
CREATE POLICY sci_webhook_inbox_relay_select ON source_control_integration.webhook_inbox
    FOR SELECT TO svc_source_control_integration_relay
    USING (processed_at IS NULL AND deleted_at IS NULL);

DROP POLICY IF EXISTS sci_webhook_inbox_relay_update ON source_control_integration.webhook_inbox;
CREATE POLICY sci_webhook_inbox_relay_update ON source_control_integration.webhook_inbox
    FOR UPDATE TO svc_source_control_integration_relay
    USING (processed_at IS NULL AND deleted_at IS NULL)
    WITH CHECK (processed_at IS NOT NULL OR attempts > 0);

DROP POLICY IF EXISTS sci_outbox_tenant_select ON source_control_integration.source_control_outbox;
CREATE POLICY sci_outbox_tenant_select ON source_control_integration.source_control_outbox
    FOR SELECT TO svc_source_control_integration
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_outbox_tenant_insert ON source_control_integration.source_control_outbox;
CREATE POLICY sci_outbox_tenant_insert ON source_control_integration.source_control_outbox
    FOR INSERT TO svc_source_control_integration
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_outbox_relay_select ON source_control_integration.source_control_outbox;
CREATE POLICY sci_outbox_relay_select ON source_control_integration.source_control_outbox
    FOR SELECT TO svc_source_control_integration_relay USING (published_at IS NULL AND deleted_at IS NULL);

DROP POLICY IF EXISTS sci_outbox_relay_update ON source_control_integration.source_control_outbox;
CREATE POLICY sci_outbox_relay_update ON source_control_integration.source_control_outbox
    FOR UPDATE TO svc_source_control_integration_relay
    USING (published_at IS NULL AND deleted_at IS NULL)
    WITH CHECK (published_at IS NOT NULL);

DROP POLICY IF EXISTS sci_outbox_prune ON source_control_integration.source_control_outbox;
CREATE POLICY sci_outbox_prune ON source_control_integration.source_control_outbox
    FOR DELETE USING (published_at IS NOT NULL);

REVOKE ALL ON FUNCTION source_control_integration.source_control_outbox_prune(INTERVAL) FROM PUBLIC;
REVOKE ALL ON FUNCTION source_control_integration.webhook_inbox_prune(TIMESTAMPTZ) FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA source_control_integration FROM PUBLIC;

GRANT SELECT, INSERT ON source_control_integration.tenant_ref TO svc_source_control_integration;
GRANT SELECT, INSERT, UPDATE ON source_control_integration.connections, source_control_integration.repositories, source_control_integration.ci_bindings, source_control_integration.ci_runs, source_control_integration.operation_ledger, source_control_integration.external_id_map, source_control_integration.webhook_inbox TO svc_source_control_integration;
GRANT SELECT, INSERT ON source_control_integration.source_control_outbox TO svc_source_control_integration;

GRANT SELECT ON source_control_integration.connections, source_control_integration.ci_runs, source_control_integration.external_id_map, source_control_integration.webhook_inbox, source_control_integration.source_control_outbox TO svc_source_control_integration_relay;
GRANT UPDATE (published_at) ON source_control_integration.source_control_outbox TO svc_source_control_integration_relay;
GRANT UPDATE (processed_at, attempts, updated_at) ON source_control_integration.webhook_inbox TO svc_source_control_integration_relay;
GRANT EXECUTE ON FUNCTION source_control_integration.source_control_outbox_prune(INTERVAL) TO svc_source_control_integration_relay;
GRANT EXECUTE ON FUNCTION source_control_integration.webhook_inbox_prune(TIMESTAMPTZ) TO svc_source_control_integration_relay;
