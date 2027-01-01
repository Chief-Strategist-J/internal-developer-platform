-- migration:      20270101260000
-- description:    drop member offboarding records
-- author:         platform-core
-- date:           2027-01-01T22:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE

DROP TABLE IF EXISTS identity_integration.identity_offboardings;
