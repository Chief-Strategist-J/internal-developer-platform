SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP INDEX IF EXISTS automated_rollback.rb_events_active_rollout_uq;
