SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE disaster_recovery.dr_failover_operations DROP CONSTRAINT IF EXISTS dr_failover_ops_mode_ck;
ALTER TABLE disaster_recovery.dr_failover_operations
    ADD CONSTRAINT dr_failover_ops_mode_ck CHECK (mode IN ('SWITCHOVER', 'FAILOVER', 'REPLICA_FAILOVER')) NOT VALID;
