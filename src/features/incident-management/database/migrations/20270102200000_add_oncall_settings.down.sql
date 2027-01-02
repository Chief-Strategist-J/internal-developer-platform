-- migration:      20270102200000
-- description:    revert: add the tenant on-call provider settings (BR-ONC-01), no default row
-- author:         platform-core
-- date:           2027-01-02T22:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | RLS | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS incident_management.oncall_settings;
