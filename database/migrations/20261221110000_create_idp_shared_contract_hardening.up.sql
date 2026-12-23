SET lock_timeout = '3s';
SET statement_timeout = '10s';

REVOKE DELETE, TRUNCATE ON
    slo_management.tenant_ref,
    slo_management.slo_definitions,
    slo_management.slo_evaluations,
    slo_management.slo_alert_dispatches,
    slo_management.error_budget_freezes,
    slo_management.budget_overrides,
    slo_management.slo_monthly_scorecards,
    slo_management.slo_outbox_events,
    slo_management.processed_events
FROM svc_slo_management, svc_platform_worker;

REVOKE UPDATE ON
    slo_management.slo_evaluations,
    slo_management.slo_monthly_scorecards,
    slo_management.slo_outbox_events,
    slo_management.processed_events
FROM svc_slo_management, svc_platform_worker;

GRANT UPDATE (published_at) ON slo_management.slo_outbox_events TO svc_slo_management, svc_platform_worker;

REVOKE DELETE, TRUNCATE ON
    service_templates.tenant_ref,
    service_templates.service_templates,
    service_templates.template_instantiations,
    service_templates.template_lineage,
    service_templates.template_upgrade_prs,
    service_templates.template_outbox_events
FROM svc_service_templates, svc_platform_worker;

REVOKE UPDATE ON service_templates.template_outbox_events FROM svc_service_templates, svc_platform_worker;

GRANT UPDATE (published_at) ON service_templates.template_outbox_events TO svc_service_templates, svc_platform_worker;

DO $$
DECLARE
    r TEXT;
BEGIN
    FOR r IN
        SELECT rolname
        FROM pg_roles
        WHERE (rolname = 'svc_orchestration' OR rolname LIKE '%\_relay')
          AND pg_has_role('svc_platform_worker', rolname, 'MEMBER')
    LOOP
        EXECUTE format('REVOKE %I FROM svc_platform_worker', r);
    END LOOP;
END $$;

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
          AND state <> 'pending_confirmation'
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
