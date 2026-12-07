-- migration:      20261207152500
-- description:    create durable tenant_billing_accounts table in cost_allocation schema per DC-17/DC-72
-- author:         platform-core
-- date:           2026-12-07T09:50:00Z
-- reversible:     NO (-- forward-only: dropping tenant billing records breaks financial traceability per DC-18)
-- lock_risk:      LOW
-- lock_impact:    CREATE TABLE (new relation only; zero contention on existing tables)
-- replica_impact: negligible (empty table DDL only)
-- backfill:       none
-- compatibility:  backward and forward compatible with app versions N and N-1
-- reason:         durable PostgreSQL backing for cross-feature TenantBillingBridge lookups
-- entity:         cost_allocation.tenant_billing_accounts
-- contract_rev:   2.0
-- lock_timeout:   3s
-- reviewers:      @platform-core, @platform-security
-- recipe:         TABLE | CHECK | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE TABLE IF NOT EXISTS cost_allocation.tenant_billing_accounts (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    billing_account_id VARCHAR(128) NOT NULL,
    currency CHAR(3) NOT NULL DEFAULT 'USD',
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ca_billing_accounts_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT ca_billing_accounts_tenant_uk UNIQUE (tenant_id),
    CONSTRAINT ca_billing_accounts_id_ck CHECK (id <> ''),
    CONSTRAINT ca_billing_accounts_acct_ck CHECK (billing_account_id <> '' AND billing_account_id = btrim(billing_account_id)),
    CONSTRAINT ca_billing_accounts_currency_ck CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT ca_billing_accounts_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED'))
);

ALTER TABLE cost_allocation.tenant_billing_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE cost_allocation.tenant_billing_accounts FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS ca_billing_tenant_isolation ON cost_allocation.tenant_billing_accounts;
CREATE POLICY ca_billing_tenant_isolation ON cost_allocation.tenant_billing_accounts
    USING (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (current_setting('app.statement_scope', true) = 'platform');

GRANT SELECT, INSERT, UPDATE ON cost_allocation.tenant_billing_accounts TO svc_cost_allocation;
