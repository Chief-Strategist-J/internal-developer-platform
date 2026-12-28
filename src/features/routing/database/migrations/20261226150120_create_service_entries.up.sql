-- migration:      20261226150120
-- description:    create routing.service_entries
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

CREATE TABLE IF NOT EXISTS routing.service_entries (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    cluster_public_id VARCHAR(128) NOT NULL,
    namespace VARCHAR(63) NOT NULL,
    name VARCHAR(63) NOT NULL,
    environment VARCHAR(31) NOT NULL,
    location VARCHAR(16) NOT NULL,
    resolution VARCHAR(8) NOT NULL,
    state VARCHAR(16) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT service_entries_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT service_entries_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT service_entries_public_id_ck CHECK (public_id ~ '^sent_[0-9a-f]{26}$'),
    CONSTRAINT service_entries_state_ck CHECK (state IN ('ACTIVE', 'DELETE_PENDING', 'DELETED')),
    CONSTRAINT service_entries_location_ck CHECK (location IN ('MESH_EXTERNAL', 'MESH_INTERNAL')),
    CONSTRAINT service_entries_resolution_ck CHECK (resolution IN ('NONE', 'STATIC', 'DNS'))
);

CREATE UNIQUE INDEX IF NOT EXISTS service_entries_name_uk
    ON routing.service_entries (tenant_id, cluster_public_id, namespace, name) WHERE state <> 'DELETED';

DROP TRIGGER IF EXISTS service_entries_touch_trg ON routing.service_entries;
CREATE TRIGGER service_entries_touch_trg
    BEFORE INSERT OR UPDATE ON routing.service_entries
    FOR EACH ROW EXECUTE FUNCTION routing.touch_row();

SELECT idp_shared.apply_tenant_isolation('routing.service_entries'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.service_entries FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON routing.service_entries TO svc_routing;
