-- description:    force row-level security on environment_management tenant tables (DC-72)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE environment_management.environments ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.environments FORCE ROW LEVEL SECURITY;
ALTER TABLE environment_management.ephemeral_previews ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.ephemeral_previews FORCE ROW LEVEL SECURITY;
ALTER TABLE environment_management.cross_env_flows ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.cross_env_flows FORCE ROW LEVEL SECURITY;
ALTER TABLE environment_management.promotions ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.promotions FORCE ROW LEVEL SECURITY;
ALTER TABLE environment_management.access_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.access_requests FORCE ROW LEVEL SECURITY;
ALTER TABLE environment_management.operation_ledger ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.operation_ledger FORCE ROW LEVEL SECURITY;
ALTER TABLE environment_management.outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.outbox FORCE ROW LEVEL SECURITY;
