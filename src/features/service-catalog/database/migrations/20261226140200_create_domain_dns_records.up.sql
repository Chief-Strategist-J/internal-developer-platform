-- migration:      20261226140200
-- description:    create domain DNS records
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

CREATE TABLE IF NOT EXISTS service_catalog.domain_dns_records (
    tenant_id VARCHAR(128) NOT NULL,
    id UUID NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    domain_id VARCHAR(128) NOT NULL,
    record_name VARCHAR(253) NOT NULL,
    record_type VARCHAR(8) NOT NULL,
    ttl_seconds INTEGER NOT NULL,
    ownership VARCHAR(16) NOT NULL,
    state VARCHAR(16) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT domain_dns_records_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT domain_dns_records_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT domain_dns_records_name_type_uk UNIQUE (tenant_id, domain_id, record_name, record_type),
    CONSTRAINT domain_dns_records_domain_fk FOREIGN KEY (tenant_id, domain_id) REFERENCES service_catalog.app_domains (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT domain_dns_records_public_id_ck CHECK (public_id ~ '^dnsr_[0-9a-f]{26}$'),
    CONSTRAINT domain_dns_records_type_ck CHECK (record_type IN ('A', 'AAAA', 'CNAME', 'TXT')),
    CONSTRAINT domain_dns_records_ttl_ck CHECK (ttl_seconds > 0),
    CONSTRAINT domain_dns_records_ownership_ck CHECK (ownership IN ('PLATFORM', 'TERRAFORM')),
    CONSTRAINT domain_dns_records_state_ck CHECK (state IN ('PENDING', 'APPLIED', 'FAILED', 'DELETE_PENDING'))
);

CREATE OR REPLACE FUNCTION service_catalog.touch_domain_dns_records()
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

DROP TRIGGER IF EXISTS domain_dns_records_touch_trg ON service_catalog.domain_dns_records;
CREATE TRIGGER domain_dns_records_touch_trg
    BEFORE INSERT OR UPDATE ON service_catalog.domain_dns_records
    FOR EACH ROW EXECUTE FUNCTION service_catalog.touch_domain_dns_records();

SELECT idp_shared.apply_tenant_isolation('service_catalog.domain_dns_records'::regclass, ARRAY['svc_service_catalog']::name[], 'tenant_id', false);
REVOKE ALL ON service_catalog.domain_dns_records FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON service_catalog.domain_dns_records TO svc_service_catalog;
