-- migration:      20261217100000
-- description:    drop self_service_provisioning.gcp_connections
-- author:         platform-core
-- date:           2026-12-17T10:00:00Z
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

DROP TABLE IF EXISTS self_service_provisioning.gcp_connections;
