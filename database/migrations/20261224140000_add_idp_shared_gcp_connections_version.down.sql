SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE self_service_provisioning.gcp_connections DROP COLUMN IF EXISTS version;
