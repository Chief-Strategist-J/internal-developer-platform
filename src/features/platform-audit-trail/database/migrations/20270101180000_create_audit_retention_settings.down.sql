-- migration:      20270101180000
-- description:    drop platform_audit_trail.retention_settings
-- author:         platform-core
-- date:           2027-01-01T15:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS platform_audit_trail.retention_settings;
