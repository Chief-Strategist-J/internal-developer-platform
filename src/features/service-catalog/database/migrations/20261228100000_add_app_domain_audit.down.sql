-- migration:      20261228100000
-- description:    revert: add audit columns and trigger to app_domains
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

DROP TRIGGER IF EXISTS app_domains_touch_trg ON service_catalog.app_domains;
DROP FUNCTION IF EXISTS service_catalog.touch_app_domains();
ALTER TABLE service_catalog.app_domains DROP COLUMN IF EXISTS created_by, DROP COLUMN IF EXISTS updated_by;
