SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS role_based_access_control.access_grant_extensions;
DROP TABLE IF EXISTS role_based_access_control.access_settings;
DROP TABLE IF EXISTS role_based_access_control.access_requests;
ALTER TABLE role_based_access_control.access_grants DROP COLUMN IF EXISTS revoked_by;
