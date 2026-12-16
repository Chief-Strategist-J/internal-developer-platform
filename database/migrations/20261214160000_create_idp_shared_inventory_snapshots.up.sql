-- Saved copies of slow external reads (cluster workloads, repository lists), one row per tenant and key.
SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS platform.inventory_snapshots (
    tenant_id    text        NOT NULL CHECK (btrim(tenant_id) <> ''),
    snapshot_key text        NOT NULL CHECK (btrim(snapshot_key) <> ''),
    payload      jsonb       NOT NULL,
    scanned_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, snapshot_key)
);

SELECT idp_shared.apply_tenant_isolation('platform.inventory_snapshots', ARRAY['svc_platform']::name[], 'tenant_id', false);

GRANT SELECT, INSERT, UPDATE ON platform.inventory_snapshots TO svc_platform;
