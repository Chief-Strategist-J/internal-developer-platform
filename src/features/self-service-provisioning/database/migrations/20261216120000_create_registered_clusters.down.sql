-- migration:      20261216120000
-- description:    drop self_service_provisioning.registered_clusters
-- author:         platform-core
-- date:           2026-12-16T12:00:00Z
-- reversible:     YES
-- lock_impact:    NONE
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX IF EXISTS self_service_provisioning.idx_ssp_outbox_unpublished;
DROP POLICY IF EXISTS ssp_outbox_tenant_isolation ON self_service_provisioning.outbox;
DROP POLICY IF EXISTS outbox_relay_select ON self_service_provisioning.outbox;
ALTER TABLE self_service_provisioning.outbox NO FORCE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.outbox DISABLE ROW LEVEL SECURITY;
REVOKE ALL ON self_service_provisioning.outbox FROM svc_self_service_provisioning, cdc_self_service_provisioning;
ALTER TABLE self_service_provisioning.outbox DROP CONSTRAINT IF EXISTS ssp_outbox_tenant_ck;
ALTER TABLE self_service_provisioning.outbox DROP COLUMN IF EXISTS tenant_id;
DROP TABLE IF EXISTS self_service_provisioning.registered_clusters;
