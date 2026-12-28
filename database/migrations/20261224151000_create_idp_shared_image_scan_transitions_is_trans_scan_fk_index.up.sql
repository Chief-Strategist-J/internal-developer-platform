-- migration:      20261224151000
-- description:    index the foreign key is_trans_scan_fk
-- author:         platform-core
-- date:           2026-12-24T15:10:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10min
-- recipe:         CREATE INDEX CONCURRENTLY

SET lock_timeout = '3s';
SET statement_timeout = '10min';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_is_trans_scan_fk ON image_security.image_scan_transitions (scan_id);
