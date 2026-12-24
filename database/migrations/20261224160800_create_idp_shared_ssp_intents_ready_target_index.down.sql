SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS self_service_provisioning.idx_ssp_intents_ready_target;
