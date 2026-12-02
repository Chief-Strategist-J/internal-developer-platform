-- migration:      20261202160000
-- description:    drop identity_integration schema and tables
-- reversible:     YES

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP SCHEMA IF EXISTS identity_integration CASCADE;
