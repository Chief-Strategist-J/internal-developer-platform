-- migration:      20270101140000
-- description:    restore the previous prune function
-- author:         platform-core
-- date:           2027-01-01T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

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
