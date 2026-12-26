-- migration:      20261226140000
-- description:    add network columns to app_domains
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

ALTER TABLE service_catalog.app_domains ALTER COLUMN app_id DROP NOT NULL;

ALTER TABLE service_catalog.app_domains
    ADD COLUMN IF NOT EXISTS gateway_public_id VARCHAR(128),
    ADD COLUMN IF NOT EXISTS dns_provider VARCHAR(16),
    ADD COLUMN IF NOT EXISTS dns_zone_ref VARCHAR(253),
    ADD COLUMN IF NOT EXISTS cloud_connection_public_id VARCHAR(128);

ALTER TABLE service_catalog.app_domains DROP CONSTRAINT IF EXISTS sc_domains_dns_provider_ck;
ALTER TABLE service_catalog.app_domains
    ADD CONSTRAINT sc_domains_dns_provider_ck CHECK (dns_provider IS NULL OR dns_provider IN ('ROUTE53', 'CLOUD_DNS', 'TERRAFORM')) NOT VALID;
ALTER TABLE service_catalog.app_domains DROP CONSTRAINT IF EXISTS sc_domains_gateway_fmt_ck;
ALTER TABLE service_catalog.app_domains
    ADD CONSTRAINT sc_domains_gateway_fmt_ck CHECK (gateway_public_id IS NULL OR gateway_public_id ~ '^mgw_[0-9a-f]{26}$') NOT VALID;
