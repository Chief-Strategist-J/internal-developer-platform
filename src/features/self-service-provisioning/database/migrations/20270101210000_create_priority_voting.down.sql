-- migration:      20270101210000
-- description:    drop self_service_provisioning priority voting tables
-- author:         platform-core
-- date:           2027-01-01T21:00:00Z
-- reversible:     YES
-- lock_impact:    NONE
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS self_service_provisioning.votes;
DROP TABLE IF EXISTS self_service_provisioning.voting_items;
DROP TABLE IF EXISTS self_service_provisioning.voting_rounds;
