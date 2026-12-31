-- migration:      20261231150000
-- description:    drop server_deployment discovery_jobs
-- reversible:     YES
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS server_deployment.discovery_jobs;
