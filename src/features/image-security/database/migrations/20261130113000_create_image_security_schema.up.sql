-- migration:      20261130113000
-- description:    create image_security schema, scans, transitions, waivers, and runtime inventory per Data Contract v1.2
-- author:         platform-core
-- date:           2026-11-30T11:30:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- rows_affected:  schema only
-- reason:         durable admission scan ledger, exception waivers, and runtime digest inventory
-- entity:         image_security
-- contract_rev:   1.2
-- lock_timeout:   3s
-- recipe:         SCHEMA | TABLE | CHECK | TRIGGER | RLS

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE SCHEMA IF NOT EXISTS image_security;

CREATE TABLE IF NOT EXISTS image_security.image_scans (
    id VARCHAR(128) PRIMARY KEY CHECK (id <> ''),
    public_id VARCHAR(128) NOT NULL UNIQUE,
    tenant_id VARCHAR(128) NOT NULL,
    namespace VARCHAR(128) NOT NULL,
    image_repository VARCHAR(255) NOT NULL,
    image_digest VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL,
    admitted BOOLEAN NOT NULL DEFAULT FALSE,
    block_reason TEXT NOT NULL DEFAULT '',
    highest_priority VARCHAR(16) NOT NULL DEFAULT '',
    prio0_count INTEGER NOT NULL DEFAULT 0,
    prio1_count INTEGER NOT NULL DEFAULT 0,
    prio2_count INTEGER NOT NULL DEFAULT 0,
    prio_u_count INTEGER NOT NULL DEFAULT 0,
    secrets_count INTEGER NOT NULL DEFAULT 0,
    has_valid_sbom BOOLEAN NOT NULL DEFAULT FALSE,
    waiver_applied BOOLEAN NOT NULL DEFAULT FALSE,
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT is_scans_tenant_id_uq UNIQUE (tenant_id, id),
    CONSTRAINT is_scans_public_id_fmt_ck CHECK (public_id ~ '^iscan_[0-9a-f]{26}$'),
    CONSTRAINT is_scans_tenant_trimmed_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT is_scans_ns_trimmed_ck CHECK (namespace <> '' AND namespace = btrim(namespace)),
    CONSTRAINT is_scans_digest_sha256_ck CHECK (image_digest ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT is_scans_status_ck CHECK (status IN ('PENDING', 'SCANNING', 'PASSED', 'BLOCKED', 'EXCEPTION_ACTIVE')),
    CONSTRAINT is_scans_counts_nonneg_ck CHECK (prio0_count >= 0 AND prio1_count >= 0 AND prio2_count >= 0 AND prio_u_count >= 0 AND secrets_count >= 0),
    CONSTRAINT is_scans_version_pos_ck CHECK (version >= 1)
);

CREATE INDEX IF NOT EXISTS idx_is_scans_tenant_digest
    ON image_security.image_scans (tenant_id, image_digest, created_at DESC);

CREATE TABLE IF NOT EXISTS image_security.image_scan_transitions (
    id VARCHAR(128) PRIMARY KEY CHECK (id <> ''),
    tenant_id VARCHAR(128) NOT NULL,
    scan_id VARCHAR(128) NOT NULL,
    from_status VARCHAR(32) NOT NULL,
    to_status VARCHAR(32) NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT is_trans_scan_fk FOREIGN KEY (scan_id) REFERENCES image_security.image_scans(id) ON DELETE CASCADE,
    CONSTRAINT is_trans_from_ck CHECK (from_status IN ('PENDING', 'SCANNING', 'PASSED', 'BLOCKED', 'EXCEPTION_ACTIVE')),
    CONSTRAINT is_trans_to_ck CHECK (to_status IN ('PENDING', 'SCANNING', 'PASSED', 'BLOCKED', 'EXCEPTION_ACTIVE'))
);

CREATE TABLE IF NOT EXISTS image_security.security_waivers (
    id VARCHAR(128) PRIMARY KEY CHECK (id <> ''),
    public_id VARCHAR(128) NOT NULL UNIQUE,
    tenant_id VARCHAR(128) NOT NULL,
    image_digest VARCHAR(128) NOT NULL,
    cve_id VARCHAR(64) NOT NULL,
    approved_by VARCHAR(128) NOT NULL,
    reason TEXT NOT NULL,
    compensating_controls TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT is_waivers_tenant_digest_cve_uq UNIQUE (tenant_id, image_digest, cve_id),
    CONSTRAINT is_waivers_public_id_fmt_ck CHECK (public_id ~ '^iwaiv_[0-9a-f]{26}$'),
    CONSTRAINT is_waivers_tenant_trimmed_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT is_waivers_digest_sha256_ck CHECK (image_digest ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT is_waivers_cve_trimmed_ck CHECK (cve_id <> '' AND cve_id = btrim(cve_id)),
    CONSTRAINT is_waivers_approver_trimmed_ck CHECK (approved_by <> '' AND approved_by = btrim(approved_by)),
    CONSTRAINT is_waivers_controls_nonempty_ck CHECK (btrim(compensating_controls) <> ''),
    CONSTRAINT is_waivers_version_pos_ck CHECK (version >= 1)
);

CREATE TABLE IF NOT EXISTS image_security.runtime_digest_inventory (
    id VARCHAR(128) PRIMARY KEY CHECK (id <> ''),
    tenant_id VARCHAR(128) NOT NULL,
    cluster_id VARCHAR(128) NOT NULL,
    namespace VARCHAR(128) NOT NULL,
    workload_name VARCHAR(128) NOT NULL,
    slot VARCHAR(32) NOT NULL,
    image_digest VARCHAR(128) NOT NULL,
    last_scanned_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT is_inv_slot_uq UNIQUE (tenant_id, cluster_id, namespace, workload_name, slot),
    CONSTRAINT is_inv_digest_sha256_ck CHECK (image_digest ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT is_inv_slot_ck CHECK (slot IN ('CONTAINER', 'INIT_CONTAINER', 'NATIVE_SIDECAR', 'IMAGE_VOLUME', 'EPHEMERAL_DEBUG'))
);

ALTER TABLE image_security.image_scans ENABLE ROW LEVEL SECURITY;
ALTER TABLE image_security.image_scan_transitions ENABLE ROW LEVEL SECURITY;
ALTER TABLE image_security.security_waivers ENABLE ROW LEVEL SECURITY;
ALTER TABLE image_security.runtime_digest_inventory ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS is_scans_tenant_isolation ON image_security.image_scans;
CREATE POLICY is_scans_tenant_isolation ON image_security.image_scans
    USING (tenant_id = current_setting('app.current_tenant', true));

DROP POLICY IF EXISTS is_trans_tenant_isolation ON image_security.image_scan_transitions;
CREATE POLICY is_trans_tenant_isolation ON image_security.image_scan_transitions
    USING (tenant_id = current_setting('app.current_tenant', true));

DROP POLICY IF EXISTS is_waivers_tenant_isolation ON image_security.security_waivers;
CREATE POLICY is_waivers_tenant_isolation ON image_security.security_waivers
    USING (tenant_id = current_setting('app.current_tenant', true));

DROP POLICY IF EXISTS is_inv_tenant_isolation ON image_security.runtime_digest_inventory;
CREATE POLICY is_inv_tenant_isolation ON image_security.runtime_digest_inventory
    USING (tenant_id = current_setting('app.current_tenant', true));

GRANT USAGE ON SCHEMA image_security TO svc_image_security;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA image_security TO svc_image_security;
