SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS image_security.images;
DROP TABLE IF EXISTS image_security.registries;
DROP FUNCTION IF EXISTS image_security.guard_registries_immutable_identity();
