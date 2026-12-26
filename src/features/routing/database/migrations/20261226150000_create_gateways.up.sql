-- migration:      20261226150000
-- description:    create routing.gateways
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

CREATE SCHEMA IF NOT EXISTS routing;

CREATE TABLE IF NOT EXISTS routing.gateways (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    cluster_public_id VARCHAR(128) NOT NULL,
    namespace VARCHAR(63) NOT NULL,
    name VARCHAR(63) NOT NULL,
    environment VARCHAR(31) NOT NULL,
    state VARCHAR(16) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT gateways_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT gateways_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT gateways_public_id_ck CHECK (public_id ~ '^mgw_[0-9a-f]{26}$'),
    CONSTRAINT gateways_state_ck CHECK (state IN ('ACTIVE', 'DELETE_PENDING', 'DELETED'))
);

CREATE OR REPLACE FUNCTION routing.touch_row()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.version <> OLD.version + 1 THEN
            RAISE EXCEPTION USING ERRCODE = '40001', MESSAGE = 'version must increase by one';
        END IF;
        NEW.created_at := OLD.created_at;
    ELSE
        NEW.created_at := now();
    END IF;
    NEW.updated_at := now();
    RETURN NEW;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS gateways_name_uk
    ON routing.gateways (tenant_id, cluster_public_id, namespace, name) WHERE state <> 'DELETED';

DROP TRIGGER IF EXISTS gateways_touch_trg ON routing.gateways;
CREATE TRIGGER gateways_touch_trg
    BEFORE INSERT OR UPDATE ON routing.gateways
    FOR EACH ROW EXECUTE FUNCTION routing.touch_row();

SELECT idp_shared.apply_tenant_isolation('routing.gateways'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.gateways FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON routing.gateways TO svc_routing;
