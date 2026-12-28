-- migration:      20261226150150
-- description:    create routing.service_entry_endpoints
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

CREATE TABLE IF NOT EXISTS routing.service_entry_endpoints (
    tenant_id UUID NOT NULL,
    service_entry_id UUID NOT NULL,
    position INTEGER NOT NULL,
    address VARCHAR(253) NOT NULL,
    port INTEGER,
    CONSTRAINT service_entry_endpoints_pk PRIMARY KEY (tenant_id, service_entry_id, position),
    CONSTRAINT service_entry_endpoints_parent_fk FOREIGN KEY (tenant_id, service_entry_id) REFERENCES routing.service_entries (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT service_entry_endpoints_position_ck CHECK (position >= 0),
    CONSTRAINT service_entry_endpoints_port_ck CHECK (port BETWEEN 1 AND 65535)
);

SELECT idp_shared.apply_tenant_isolation('routing.service_entry_endpoints'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.service_entry_endpoints FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON routing.service_entry_endpoints TO svc_routing;
