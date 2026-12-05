-- migration:      20261205150000
-- description:    create platform.idempotency_record storage ledger with fencing and pending confirmation state
-- author:         platform-core
-- date:           2026-12-05T15:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- rows_affected:  schema only
-- reason:         API Contract v2.0 AP-41 storage-backed idempotency ledger replacing in-memory map on multi-replica ingress
-- entity:         platform
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         SCHEMA | TABLE | INDEX | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE SCHEMA IF NOT EXISTS platform;

CREATE TABLE IF NOT EXISTS platform.idempotency_record (
    principal_id TEXT NOT NULL CHECK (principal_id <> ''),
    route_template TEXT NOT NULL CHECK (route_template <> ''),
    idempotency_key TEXT NOT NULL CHECK (idempotency_key <> '' AND char_length(idempotency_key) <= 128),
    fingerprint TEXT NOT NULL CHECK (fingerprint <> ''),
    state TEXT NOT NULL CHECK (state IN ('in_progress', 'completed', 'pending_confirmation')),
    fence BIGINT NOT NULL DEFAULT 1 CHECK (fence >= 1),
    response_status INTEGER,
    response_headers JSONB NOT NULL DEFAULT '{}'::jsonb,
    response_body BYTEA,
    operation_public_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    lease_until TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT platform_idempotency_record_pk PRIMARY KEY (principal_id, route_template, idempotency_key),
    CONSTRAINT platform_idempotency_headers_json_ck CHECK (jsonb_typeof(response_headers) = 'object')
);

CREATE INDEX IF NOT EXISTS idx_platform_idempotency_expires_at
    ON platform.idempotency_record (expires_at);

CREATE INDEX IF NOT EXISTS idx_platform_idempotency_state_lease
    ON platform.idempotency_record (state, lease_until)
    WHERE state IN ('in_progress', 'pending_confirmation');

DO $$
DECLARE
    target_role TEXT;
    role_names TEXT[] := ARRAY['svc_platform', 'svc_environment_management'];
BEGIN
    FOREACH target_role IN ARRAY role_names LOOP
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = target_role) THEN
            EXECUTE format('GRANT USAGE ON SCHEMA platform TO %I', target_role);
            EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON platform.idempotency_record TO %I', target_role);
        END IF;
    END LOOP;
END $$;
