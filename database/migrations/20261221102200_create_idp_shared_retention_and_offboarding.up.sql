SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE SCHEMA IF NOT EXISTS platform;

CREATE TABLE IF NOT EXISTS platform.legal_holds (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   TEXT NOT NULL,
    subject_id  TEXT NOT NULL DEFAULT '',
    reason      TEXT NOT NULL,
    released_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_platform_legal_holds_active
    ON platform.legal_holds (tenant_id, released_at)
    WHERE released_at IS NULL;

ALTER TABLE platform.legal_holds ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform.legal_holds FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS platform_legal_holds_tenant ON platform.legal_holds;
CREATE POLICY platform_legal_holds_tenant ON platform.legal_holds
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

CREATE TABLE IF NOT EXISTS platform.retention_evidence (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    table_name    TEXT NOT NULL,
    deleted_count BIGINT NOT NULL CHECK (deleted_count >= 0),
    executed_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS platform.tenant_offboarding_events (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    TEXT NOT NULL,
    status       TEXT NOT NULL CHECK (status IN ('STARTED', 'BLOCKED_LEGAL_HOLD', 'COMPLETED')),
    deleted_rows JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ
);

ALTER TABLE platform.tenant_offboarding_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform.tenant_offboarding_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS platform_offboarding_tenant ON platform.tenant_offboarding_events;
CREATE POLICY platform_offboarding_tenant ON platform.tenant_offboarding_events
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

CREATE OR REPLACE FUNCTION platform.prune_expired_records(p_batch_limit INT DEFAULT 500)
RETURNS TABLE(table_name TEXT, deleted_count BIGINT)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public, platform
AS $$
DECLARE
    v_count BIGINT;
BEGIN
    WITH doomed AS (
        SELECT ctid FROM platform.idempotency_record
        WHERE expires_at <= NOW()
        ORDER BY expires_at
        LIMIT GREATEST(p_batch_limit, 1)
    ),
    deleted AS (
        DELETE FROM platform.idempotency_record r
        USING doomed d WHERE r.ctid = d.ctid
        RETURNING 1
    )
    SELECT COUNT(*) INTO v_count FROM deleted;
    IF v_count > 0 THEN
        INSERT INTO platform.retention_evidence (table_name, deleted_count) VALUES ('platform.idempotency_record', v_count);
    END IF;
    table_name := 'platform.idempotency_record'; deleted_count := v_count; RETURN NEXT;

    WITH doomed AS (
        SELECT ctid FROM identity_integration.identity_oidc_states
        WHERE expires_at <= NOW()
        ORDER BY expires_at
        LIMIT GREATEST(p_batch_limit, 1)
    ),
    deleted AS (
        DELETE FROM identity_integration.identity_oidc_states t
        USING doomed d WHERE t.ctid = d.ctid
        RETURNING 1
    )
    SELECT COUNT(*) INTO v_count FROM deleted;
    IF v_count > 0 THEN
        INSERT INTO platform.retention_evidence (table_name, deleted_count) VALUES ('identity_integration.identity_oidc_states', v_count);
    END IF;
    table_name := 'identity_integration.identity_oidc_states'; deleted_count := v_count; RETURN NEXT;

    WITH doomed AS (
        SELECT m.ctid FROM identity_integration.identity_revocation_markers m
        WHERE m.expires_at <= NOW()
          AND NOT EXISTS (
              SELECT 1 FROM platform.legal_holds lh
              WHERE lh.released_at IS NULL AND lh.tenant_id = m.tenant_id
          )
        ORDER BY m.expires_at
        LIMIT GREATEST(p_batch_limit, 1)
    ),
    deleted AS (
        DELETE FROM identity_integration.identity_revocation_markers t
        USING doomed d WHERE t.ctid = d.ctid
        RETURNING 1
    )
    SELECT COUNT(*) INTO v_count FROM deleted;
    IF v_count > 0 THEN
        INSERT INTO platform.retention_evidence (table_name, deleted_count) VALUES ('identity_integration.identity_revocation_markers', v_count);
    END IF;
    table_name := 'identity_integration.identity_revocation_markers'; deleted_count := v_count; RETURN NEXT;

    WITH doomed AS (
        SELECT s.ctid FROM image_security.vex_statements s
        WHERE s.expires_at <= NOW()
          AND NOT EXISTS (
              SELECT 1 FROM platform.legal_holds lh
              WHERE lh.released_at IS NULL AND lh.tenant_id = s.tenant_id
          )
        ORDER BY s.expires_at
        LIMIT GREATEST(p_batch_limit, 1)
    ),
    deleted AS (
        DELETE FROM image_security.vex_statements t
        USING doomed d WHERE t.ctid = d.ctid
        RETURNING 1
    )
    SELECT COUNT(*) INTO v_count FROM deleted;
    IF v_count > 0 THEN
        INSERT INTO platform.retention_evidence (table_name, deleted_count) VALUES ('image_security.vex_statements', v_count);
    END IF;
    table_name := 'image_security.vex_statements'; deleted_count := v_count; RETURN NEXT;

    WITH doomed AS (
        SELECT q.ctid FROM image_security.digest_quarantines q
        WHERE q.expires_at <= NOW()
          AND NOT EXISTS (
              SELECT 1 FROM platform.legal_holds lh
              WHERE lh.released_at IS NULL AND lh.tenant_id = q.tenant_id
          )
        ORDER BY q.expires_at
        LIMIT GREATEST(p_batch_limit, 1)
    ),
    deleted AS (
        DELETE FROM image_security.digest_quarantines t
        USING doomed d WHERE t.ctid = d.ctid
        RETURNING 1
    )
    SELECT COUNT(*) INTO v_count FROM deleted;
    IF v_count > 0 THEN
        INSERT INTO platform.retention_evidence (table_name, deleted_count) VALUES ('image_security.digest_quarantines', v_count);
    END IF;
    table_name := 'image_security.digest_quarantines'; deleted_count := v_count; RETURN NEXT;

    WITH doomed AS (
        SELECT ctid FROM deployment_orchestrator.step_leases
        WHERE expires_at <= NOW()
        ORDER BY expires_at
        LIMIT GREATEST(p_batch_limit, 1)
    ),
    deleted AS (
        DELETE FROM deployment_orchestrator.step_leases t
        USING doomed d WHERE t.ctid = d.ctid
        RETURNING 1
    )
    SELECT COUNT(*) INTO v_count FROM deleted;
    IF v_count > 0 THEN
        INSERT INTO platform.retention_evidence (table_name, deleted_count) VALUES ('deployment_orchestrator.step_leases', v_count);
    END IF;
    table_name := 'deployment_orchestrator.step_leases'; deleted_count := v_count; RETURN NEXT;
END;
$$;

CREATE OR REPLACE FUNCTION platform.offboard_tenant(p_tenant_id TEXT, p_batch_limit INT DEFAULT 1000)
RETURNS TEXT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public, platform
AS $$
DECLARE
    v_held BOOLEAN;
    v_counts JSONB := '{}'::jsonb;
    v_rows BIGINT;
BEGIN
    SELECT EXISTS (
        SELECT 1 FROM platform.legal_holds
        WHERE tenant_id = p_tenant_id AND released_at IS NULL
    ) INTO v_held;
    IF v_held THEN
        INSERT INTO platform.tenant_offboarding_events (tenant_id, status, deleted_rows)
        VALUES (p_tenant_id, 'BLOCKED_LEGAL_HOLD', v_counts);
        RETURN 'BLOCKED_LEGAL_HOLD';
    END IF;

    DELETE FROM identity_integration.identity_revocation_markers
    WHERE ctid IN (SELECT ctid FROM identity_integration.identity_revocation_markers WHERE tenant_id = p_tenant_id LIMIT p_batch_limit);
    GET DIAGNOSTICS v_rows = ROW_COUNT;
    v_counts := v_counts || jsonb_build_object('identity_integration.identity_revocation_markers', v_rows);

    DELETE FROM image_security.digest_quarantines
    WHERE ctid IN (SELECT ctid FROM image_security.digest_quarantines WHERE tenant_id = p_tenant_id LIMIT p_batch_limit);
    GET DIAGNOSTICS v_rows = ROW_COUNT;
    v_counts := v_counts || jsonb_build_object('image_security.digest_quarantines', v_rows);

    DELETE FROM image_security.vex_statements
    WHERE ctid IN (SELECT ctid FROM image_security.vex_statements WHERE tenant_id = p_tenant_id LIMIT p_batch_limit);
    GET DIAGNOSTICS v_rows = ROW_COUNT;
    v_counts := v_counts || jsonb_build_object('image_security.vex_statements', v_rows);

    DELETE FROM self_service_provisioning.dns_cooldowns
    WHERE ctid IN (SELECT ctid FROM self_service_provisioning.dns_cooldowns WHERE tenant_id = p_tenant_id LIMIT p_batch_limit);
    GET DIAGNOSTICS v_rows = ROW_COUNT;
    v_counts := v_counts || jsonb_build_object('self_service_provisioning.dns_cooldowns', v_rows);

    INSERT INTO platform.tenant_offboarding_events (tenant_id, status, deleted_rows, completed_at)
    VALUES (p_tenant_id, 'COMPLETED', v_counts, NOW());
    RETURN 'COMPLETED';
END;
$$;
