-- migration:      20261214140000
-- description:    add local_workspaces, execution_jobs, execution_logs and webhook_inbox DLQ columns with RLS, triggers and least-privilege grants
-- author:         platform-core
-- date:           2026-12-14T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (new tables plus additive nullable/default columns on webhook_inbox)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (n_minus_1 safe)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | INDEX | TRIGGER | FORCE RLS | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS source_control_integration.local_workspaces (
    id UUID NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    repository_id UUID NOT NULL,
    repository_public_id VARCHAR(128) NOT NULL,
    owner_subject_id VARCHAR(128) NOT NULL,
    workspace_relpath VARCHAR(512) NOT NULL,
    current_branch VARCHAR(255) NOT NULL DEFAULT '',
    head_sha VARCHAR(64) NOT NULL DEFAULT '',
    state VARCHAR(32) NOT NULL,
    state_reason TEXT NOT NULL DEFAULT '',
    last_used_at TIMESTAMPTZ,
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT local_workspaces_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT local_workspaces_public_id_uk UNIQUE (public_id),
    CONSTRAINT local_workspaces_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT local_workspaces_public_id_ck CHECK (public_id ~ '^scw_[0-9a-f]{32}$'),
    CONSTRAINT local_workspaces_owner_ck CHECK (owner_subject_id <> '' AND owner_subject_id = btrim(owner_subject_id)),
    CONSTRAINT local_workspaces_relpath_ck CHECK (workspace_relpath <> '' AND workspace_relpath = btrim(workspace_relpath)),
    CONSTRAINT local_workspaces_sha_ck CHECK (head_sha = '' OR head_sha ~ '^[0-9a-f]{7,64}$'),
    CONSTRAINT local_workspaces_state_ck CHECK (state IN ('READY', 'LOCKED', 'FAILED', 'CLEANED')),
    CONSTRAINT local_workspaces_version_ck CHECK (version >= 1),
    CONSTRAINT local_workspaces_repo_fk FOREIGN KEY (tenant_id, repository_id)
        REFERENCES source_control_integration.repositories (tenant_id, id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX IF NOT EXISTS local_workspaces_owner_repo_uk
    ON source_control_integration.local_workspaces (tenant_id, owner_subject_id, repository_id)
    WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS source_control_integration.execution_jobs (
    id UUID NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    workspace_id UUID NOT NULL,
    workspace_public_id VARCHAR(128) NOT NULL,
    repository_id UUID NOT NULL,
    repository_public_id VARCHAR(128) NOT NULL,
    actor_subject_id VARCHAR(128) NOT NULL,
    operation VARCHAR(32) NOT NULL,
    status VARCHAR(32) NOT NULL,
    idempotency_key VARCHAR(128) NOT NULL,
    params_digest VARCHAR(64) NOT NULL,
    params_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    result_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_code VARCHAR(64) NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    traceparent TEXT NOT NULL DEFAULT '',
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT execution_jobs_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT execution_jobs_public_id_uk UNIQUE (public_id),
    CONSTRAINT execution_jobs_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT execution_jobs_public_id_ck CHECK (public_id ~ '^scj_[0-9a-f]{32}$'),
    CONSTRAINT execution_jobs_actor_ck CHECK (actor_subject_id <> '' AND actor_subject_id = btrim(actor_subject_id)),
    CONSTRAINT execution_jobs_op_ck CHECK (operation IN ('clone', 'fetch', 'checkout', 'pull', 'commit', 'push', 'compare')),
    CONSTRAINT execution_jobs_status_ck CHECK (status IN ('QUEUED', 'RUNNING', 'SUCCEEDED', 'FAILED', 'CANCELLED')),
    CONSTRAINT execution_jobs_key_ck CHECK (idempotency_key <> '' AND idempotency_key = btrim(idempotency_key)),
    CONSTRAINT execution_jobs_digest_ck CHECK (params_digest ~ '^[0-9a-f]{64}$'),
    CONSTRAINT execution_jobs_params_ck CHECK (jsonb_typeof(params_json) = 'object'),
    CONSTRAINT execution_jobs_result_ck CHECK (jsonb_typeof(result_json) = 'object'),
    CONSTRAINT execution_jobs_finished_ck CHECK ((status IN ('SUCCEEDED', 'FAILED', 'CANCELLED')) = (finished_at IS NOT NULL)),
    CONSTRAINT execution_jobs_version_ck CHECK (version >= 1),
    CONSTRAINT execution_jobs_ws_fk FOREIGN KEY (tenant_id, workspace_id)
        REFERENCES source_control_integration.local_workspaces (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT execution_jobs_repo_fk FOREIGN KEY (tenant_id, repository_id)
        REFERENCES source_control_integration.repositories (tenant_id, id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX IF NOT EXISTS execution_jobs_idemp_uk
    ON source_control_integration.execution_jobs (tenant_id, repository_id, idempotency_key)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_sci_execution_jobs_queued
    ON source_control_integration.execution_jobs (created_at, id)
    WHERE status = 'QUEUED' AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS source_control_integration.execution_logs (
    id UUID NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    job_id UUID NOT NULL,
    job_public_id VARCHAR(128) NOT NULL,
    seq INTEGER NOT NULL,
    stream VARCHAR(16) NOT NULL,
    chunk TEXT NOT NULL,
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT execution_logs_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT execution_logs_public_id_uk UNIQUE (public_id),
    CONSTRAINT execution_logs_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT execution_logs_public_id_ck CHECK (public_id ~ '^scl_[0-9a-f]{32}$'),
    CONSTRAINT execution_logs_seq_ck CHECK (seq >= 0),
    CONSTRAINT execution_logs_stream_ck CHECK (stream IN ('stdout', 'stderr', 'system')),
    CONSTRAINT execution_logs_version_ck CHECK (version >= 1),
    CONSTRAINT execution_logs_job_fk FOREIGN KEY (tenant_id, job_id)
        REFERENCES source_control_integration.execution_jobs (tenant_id, id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX IF NOT EXISTS execution_logs_job_seq_uk
    ON source_control_integration.execution_logs (tenant_id, job_id, seq)
    WHERE deleted_at IS NULL;

ALTER TABLE source_control_integration.webhook_inbox
    ADD COLUMN IF NOT EXISTS dead_lettered_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_error TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS traceparent TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_sci_webhook_inbox_dlq
    ON source_control_integration.webhook_inbox (tenant_id, dead_lettered_at, id)
    WHERE dead_lettered_at IS NOT NULL AND deleted_at IS NULL;

CREATE OR REPLACE FUNCTION source_control_integration.local_workspaces_guard_update()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
    IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR NEW.public_id <> OLD.public_id
       OR NEW.correlation_id <> OLD.correlation_id OR NEW.repository_id <> OLD.repository_id
       OR NEW.owner_subject_id <> OLD.owner_subject_id OR NEW.workspace_relpath <> OLD.workspace_relpath THEN
        RAISE EXCEPTION 'source_control_integration: immutable local_workspace column cannot change' USING ERRCODE = 'P0001';
    END IF;
    IF OLD.state = 'CLEANED' THEN
        RAISE EXCEPTION 'source_control_integration: CLEANED workspace is terminal' USING ERRCODE = 'P0001';
    END IF;
    IF NEW.version <> OLD.version + 1 THEN
        RAISE EXCEPTION 'source_control_integration: optimistic version must increment by 1' USING ERRCODE = 'P0001';
    END IF;
    NEW.updated_at := NOW();
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS local_workspaces_guard_update ON source_control_integration.local_workspaces;
CREATE TRIGGER local_workspaces_guard_update
    BEFORE UPDATE ON source_control_integration.local_workspaces
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.local_workspaces_guard_update();

CREATE OR REPLACE FUNCTION source_control_integration.execution_jobs_guard_update()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
    IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR NEW.public_id <> OLD.public_id
       OR NEW.correlation_id <> OLD.correlation_id OR NEW.workspace_id <> OLD.workspace_id
       OR NEW.repository_id <> OLD.repository_id OR NEW.actor_subject_id <> OLD.actor_subject_id
       OR NEW.operation <> OLD.operation OR NEW.idempotency_key <> OLD.idempotency_key
       OR NEW.params_digest <> OLD.params_digest THEN
        RAISE EXCEPTION 'source_control_integration: immutable execution_job column cannot change' USING ERRCODE = 'P0001';
    END IF;
    IF OLD.status IN ('SUCCEEDED', 'FAILED', 'CANCELLED') THEN
        RAISE EXCEPTION 'source_control_integration: terminal execution_job is immutable' USING ERRCODE = 'P0001';
    END IF;
    IF NEW.status <> OLD.status AND NOT (
        (OLD.status = 'QUEUED' AND NEW.status IN ('RUNNING', 'CANCELLED'))
        OR (OLD.status = 'RUNNING' AND NEW.status IN ('SUCCEEDED', 'FAILED', 'CANCELLED'))
    ) THEN
        RAISE EXCEPTION 'source_control_integration: illegal execution_job transition % -> %', OLD.status, NEW.status USING ERRCODE = 'P0001';
    END IF;
    IF NEW.version <> OLD.version + 1 THEN
        RAISE EXCEPTION 'source_control_integration: optimistic version must increment by 1' USING ERRCODE = 'P0001';
    END IF;
    NEW.updated_at := NOW();
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS execution_jobs_guard_update ON source_control_integration.execution_jobs;
CREATE TRIGGER execution_jobs_guard_update
    BEFORE UPDATE ON source_control_integration.execution_jobs
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.execution_jobs_guard_update();

DROP TRIGGER IF EXISTS local_workspaces_no_delete ON source_control_integration.local_workspaces;
CREATE TRIGGER local_workspaces_no_delete
    BEFORE DELETE ON source_control_integration.local_workspaces
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.reject_mutation();

DROP TRIGGER IF EXISTS execution_jobs_no_delete ON source_control_integration.execution_jobs;
CREATE TRIGGER execution_jobs_no_delete
    BEFORE DELETE ON source_control_integration.execution_jobs
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.reject_mutation();

DROP TRIGGER IF EXISTS execution_logs_no_update ON source_control_integration.execution_logs;
CREATE TRIGGER execution_logs_no_update
    BEFORE UPDATE ON source_control_integration.execution_logs
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.reject_mutation();

DROP TRIGGER IF EXISTS execution_logs_no_delete ON source_control_integration.execution_logs;
CREATE TRIGGER execution_logs_no_delete
    BEFORE DELETE ON source_control_integration.execution_logs
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.reject_mutation();

ALTER TABLE source_control_integration.local_workspaces ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.local_workspaces FORCE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.execution_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.execution_jobs FORCE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.execution_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.execution_logs FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS sci_local_workspaces_tenant ON source_control_integration.local_workspaces;
CREATE POLICY sci_local_workspaces_tenant ON source_control_integration.local_workspaces
    FOR ALL TO svc_source_control_integration
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_local_workspaces_relay ON source_control_integration.local_workspaces;
CREATE POLICY sci_local_workspaces_relay ON source_control_integration.local_workspaces
    FOR ALL TO svc_source_control_integration_relay
    USING (deleted_at IS NULL)
    WITH CHECK (deleted_at IS NULL);

DROP POLICY IF EXISTS sci_execution_jobs_tenant ON source_control_integration.execution_jobs;
CREATE POLICY sci_execution_jobs_tenant ON source_control_integration.execution_jobs
    FOR ALL TO svc_source_control_integration
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_execution_jobs_relay_select ON source_control_integration.execution_jobs;
CREATE POLICY sci_execution_jobs_relay_select ON source_control_integration.execution_jobs
    FOR SELECT TO svc_source_control_integration_relay
    USING (deleted_at IS NULL);

DROP POLICY IF EXISTS sci_execution_jobs_relay_update ON source_control_integration.execution_jobs;
CREATE POLICY sci_execution_jobs_relay_update ON source_control_integration.execution_jobs
    FOR UPDATE TO svc_source_control_integration_relay
    USING (status IN ('QUEUED', 'RUNNING') AND deleted_at IS NULL)
    WITH CHECK (status IN ('RUNNING', 'SUCCEEDED', 'FAILED', 'CANCELLED') AND deleted_at IS NULL);

DROP POLICY IF EXISTS sci_execution_logs_tenant ON source_control_integration.execution_logs;
CREATE POLICY sci_execution_logs_tenant ON source_control_integration.execution_logs
    FOR ALL TO svc_source_control_integration
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS sci_execution_logs_relay ON source_control_integration.execution_logs;
CREATE POLICY sci_execution_logs_relay ON source_control_integration.execution_logs
    FOR ALL TO svc_source_control_integration_relay
    USING (deleted_at IS NULL)
    WITH CHECK (deleted_at IS NULL);

DROP POLICY IF EXISTS sci_webhook_inbox_relay_select ON source_control_integration.webhook_inbox;
CREATE POLICY sci_webhook_inbox_relay_select ON source_control_integration.webhook_inbox
    FOR SELECT TO svc_source_control_integration_relay
    USING (processed_at IS NULL AND dead_lettered_at IS NULL AND deleted_at IS NULL);

DROP POLICY IF EXISTS sci_webhook_inbox_relay_update ON source_control_integration.webhook_inbox;
CREATE POLICY sci_webhook_inbox_relay_update ON source_control_integration.webhook_inbox
    FOR UPDATE TO svc_source_control_integration_relay
    USING (processed_at IS NULL AND dead_lettered_at IS NULL AND deleted_at IS NULL)
    WITH CHECK (processed_at IS NOT NULL OR attempts > 0 OR dead_lettered_at IS NOT NULL);

REVOKE ALL ON TABLE source_control_integration.local_workspaces, source_control_integration.execution_jobs, source_control_integration.execution_logs FROM PUBLIC;

GRANT SELECT, INSERT, UPDATE ON source_control_integration.local_workspaces, source_control_integration.execution_jobs TO svc_source_control_integration;
GRANT SELECT, INSERT ON source_control_integration.execution_logs TO svc_source_control_integration;

GRANT SELECT, UPDATE (current_branch, head_sha, state, state_reason, last_used_at, version, updated_at) ON source_control_integration.local_workspaces TO svc_source_control_integration_relay;
GRANT SELECT, UPDATE (status, result_json, error_code, error_message, version, updated_at, started_at, finished_at) ON source_control_integration.execution_jobs TO svc_source_control_integration_relay;
GRANT SELECT, INSERT ON source_control_integration.execution_logs TO svc_source_control_integration_relay;
GRANT UPDATE (processed_at, attempts, updated_at, dead_lettered_at, last_error) ON source_control_integration.webhook_inbox TO svc_source_control_integration_relay;
