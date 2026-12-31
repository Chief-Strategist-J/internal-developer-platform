-- migration:      20261231170000
-- reversible:     YES

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS server_deployment.monitoring_integrations;
DROP FUNCTION IF EXISTS server_deployment.touch_versioned_row();
