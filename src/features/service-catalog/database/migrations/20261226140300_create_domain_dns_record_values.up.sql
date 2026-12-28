-- migration:      20261226140300
-- description:    create ordered DNS record values
-- author:         platform-core
-- date:           2026-12-26T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS service_catalog.domain_dns_record_values (
    tenant_id VARCHAR(128) NOT NULL,
    record_id UUID NOT NULL,
    position INTEGER NOT NULL,
    value VARCHAR(4096) NOT NULL,
    CONSTRAINT domain_dns_record_values_pk PRIMARY KEY (tenant_id, record_id, position),
    CONSTRAINT domain_dns_record_values_record_fk FOREIGN KEY (tenant_id, record_id) REFERENCES service_catalog.domain_dns_records (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT domain_dns_record_values_position_ck CHECK (position >= 0),
    CONSTRAINT domain_dns_record_values_value_ck CHECK (value <> '')
);

SELECT idp_shared.apply_tenant_isolation('service_catalog.domain_dns_record_values'::regclass, ARRAY['svc_service_catalog']::name[], 'tenant_id', false);
REVOKE ALL ON service_catalog.domain_dns_record_values FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON service_catalog.domain_dns_record_values TO svc_service_catalog;
