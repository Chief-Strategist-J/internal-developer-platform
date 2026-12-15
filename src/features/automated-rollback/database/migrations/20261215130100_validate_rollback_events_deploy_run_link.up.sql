-- migration:      20261215130100
-- description:    validate the NOT VALID deploy run link checks added by 20261215130000 (DC-118)
-- author:         platform-core
-- date:           2026-12-15T13:01:00Z
-- reversible:     YES
-- lock_impact:    LOW (VALIDATE CONSTRAINT takes SHARE UPDATE EXCLUSIVE and does not block writes)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 5min
-- recipe:         CHECK

SET lock_timeout = '3s';
SET statement_timeout = '5min';

ALTER TABLE automated_rollback.rollback_events VALIDATE CONSTRAINT rb_events_deploy_run_fmt_ck;
ALTER TABLE automated_rollback.rollback_events VALIDATE CONSTRAINT rb_events_image_digest_ck;
