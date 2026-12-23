SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TRIGGER IF EXISTS trg_image_security_outbox_immutable ON image_security.outbox;
DROP FUNCTION IF EXISTS image_security.outbox_guard_immutable();
DROP TABLE IF EXISTS image_security.outbox;
