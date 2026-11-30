SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP TABLE IF EXISTS image_security.runtime_digest_inventory;
DROP TABLE IF EXISTS image_security.security_waivers;
DROP TABLE IF EXISTS image_security.image_scan_transitions;
DROP TABLE IF EXISTS image_security.image_scans;
DROP SCHEMA IF EXISTS image_security CASCADE;
