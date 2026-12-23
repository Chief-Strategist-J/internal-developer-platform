-- description:    force row-level security on self_service_provisioning tenant tables (DC-72)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE self_service_provisioning.provisioning_intents ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.provisioning_intents FORCE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.provisioning_reservations ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.provisioning_reservations FORCE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.provisioning_approvals ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.provisioning_approvals FORCE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.retention_decisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.retention_decisions FORCE ROW LEVEL SECURITY;
