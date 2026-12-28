-- migration:      20261226150190
-- description:    create routing.namespace_enrollments
-- author:         platform-core
-- date:           2026-12-26T15:00:00Z
-- reversible:     YES
-- lock_impact:    NONE (new object)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS routing.namespace_enrollments (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    cluster_public_id VARCHAR(128) NOT NULL,
    namespace VARCHAR(63) NOT NULL,
    environment VARCHAR(31) NOT NULL,
    desired VARCHAR(16) NOT NULL,
    acknowledged_by VARCHAR(128) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT namespace_enrollments_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT namespace_enrollments_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT namespace_enrollments_public_id_ck CHECK (public_id ~ '^menr_[0-9a-f]{26}$'),
    CONSTRAINT namespace_enrollments_namespace_uk UNIQUE (tenant_id, cluster_public_id, namespace),
    CONSTRAINT namespace_enrollments_desired_ck CHECK (desired IN ('ENROLLED', 'UNENROLLED'))
);

DROP TRIGGER IF EXISTS namespace_enrollments_touch_trg ON routing.namespace_enrollments;
CREATE TRIGGER namespace_enrollments_touch_trg
    BEFORE INSERT OR UPDATE ON routing.namespace_enrollments
    FOR EACH ROW EXECUTE FUNCTION routing.touch_row();

SELECT idp_shared.apply_tenant_isolation('routing.namespace_enrollments'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.namespace_enrollments FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON routing.namespace_enrollments TO svc_routing;
