-- migration:      20261226150140
-- description:    create routing.service_entry_ports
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

CREATE TABLE IF NOT EXISTS routing.service_entry_ports (
    tenant_id UUID NOT NULL,
    service_entry_id UUID NOT NULL,
    position INTEGER NOT NULL,
    port INTEGER NOT NULL,
    name VARCHAR(63) NOT NULL,
    protocol VARCHAR(8) NOT NULL,
    CONSTRAINT service_entry_ports_pk PRIMARY KEY (tenant_id, service_entry_id, position),
    CONSTRAINT service_entry_ports_parent_fk FOREIGN KEY (tenant_id, service_entry_id) REFERENCES routing.service_entries (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT service_entry_ports_position_ck CHECK (position >= 0),
    CONSTRAINT service_entry_ports_protocol_ck CHECK (protocol IN ('HTTP', 'HTTPS', 'TLS', 'TCP', 'GRPC', 'HTTP2')),
    CONSTRAINT service_entry_ports_port_ck CHECK (port BETWEEN 1 AND 65535)
);

SELECT idp_shared.apply_tenant_isolation('routing.service_entry_ports'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.service_entry_ports FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON routing.service_entry_ports TO svc_routing;
