SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE disaster_recovery.dr_failover_operations VALIDATE CONSTRAINT dr_failover_ops_mode_ck;
