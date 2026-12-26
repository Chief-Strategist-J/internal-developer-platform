-- migration:      20261226140000
-- description:    revert: add network columns to app_domains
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

ALTER TABLE service_catalog.app_domains DROP CONSTRAINT IF EXISTS sc_domains_dns_provider_ck;
ALTER TABLE service_catalog.app_domains DROP CONSTRAINT IF EXISTS sc_domains_gateway_fmt_ck;
ALTER TABLE service_catalog.app_domains
    DROP COLUMN IF EXISTS gateway_public_id,
    DROP COLUMN IF EXISTS dns_provider,
    DROP COLUMN IF EXISTS dns_zone_ref,
    DROP COLUMN IF EXISTS cloud_connection_public_id;
-- app_id stays nullable: domains without an app would block SET NOT NULL.
