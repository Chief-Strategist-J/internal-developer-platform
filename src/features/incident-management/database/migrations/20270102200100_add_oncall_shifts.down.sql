-- migration:      20270102200100
-- description:    revert: add native on-call shifts (BR-ONC-02)
-- author:         platform-core
-- date:           2027-01-02T22:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | INDEX | RLS | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS incident_management.oncall_shifts;
