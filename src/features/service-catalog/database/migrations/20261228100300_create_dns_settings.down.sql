-- migration:      20261228100300
-- description:    revert: create per-tenant DNS settings
-- author:         platform-core
-- date:           2026-12-28T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS service_catalog.dns_settings;
DROP FUNCTION IF EXISTS service_catalog.touch_dns_settings();
