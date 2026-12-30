SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE image_security.runtime_digest_inventory DROP COLUMN IF EXISTS image_repository;
