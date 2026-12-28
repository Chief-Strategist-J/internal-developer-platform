-- migration:      20261226150040
-- description:    create routing.virtual_service_hosts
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

CREATE TABLE IF NOT EXISTS routing.virtual_service_hosts (
    tenant_id UUID NOT NULL,
    virtual_service_id UUID NOT NULL,
    position INTEGER NOT NULL,
    host VARCHAR(253) NOT NULL,
    CONSTRAINT virtual_service_hosts_pk PRIMARY KEY (tenant_id, virtual_service_id, position),
    CONSTRAINT virtual_service_hosts_parent_fk FOREIGN KEY (tenant_id, virtual_service_id) REFERENCES routing.virtual_services (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT virtual_service_hosts_position_ck CHECK (position >= 0)
);

SELECT idp_shared.apply_tenant_isolation('routing.virtual_service_hosts'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.virtual_service_hosts FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON routing.virtual_service_hosts TO svc_routing;
