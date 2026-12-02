-- migration:      20261202140000
-- description:    rollback vex_statements and digest_quarantines tables
-- reversible:     YES

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP TABLE IF EXISTS image_security.digest_quarantines;
DROP TABLE IF EXISTS image_security.vex_statements;
