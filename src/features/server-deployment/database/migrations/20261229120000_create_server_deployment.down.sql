-- migration:      20261229120000
-- description:    drop server_deployment tables
-- author:         platform-core
-- date:           2026-12-29T12:00:00Z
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

DROP TABLE IF EXISTS server_deployment.outbox_events;
DROP TABLE IF EXISTS server_deployment.releases;
DROP TABLE IF EXISTS server_deployment.apps;
DROP TABLE IF EXISTS server_deployment.servers;
