-- migration:      20261226140100
-- description:    validate network checks on app_domains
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

ALTER TABLE service_catalog.app_domains VALIDATE CONSTRAINT sc_domains_dns_provider_ck;
ALTER TABLE service_catalog.app_domains VALIDATE CONSTRAINT sc_domains_gateway_fmt_ck;
