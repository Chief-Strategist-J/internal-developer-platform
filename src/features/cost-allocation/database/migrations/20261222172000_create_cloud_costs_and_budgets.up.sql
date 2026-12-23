-- description:    create cloud_cost_records and cloud_budgets tables with strict tenant isolation (DC-72)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS cost_allocation.cloud_cost_records (
    tenant_id            VARCHAR(128)  NOT NULL,
    id                   VARCHAR(128)  NOT NULL,
    usage_date           DATE          NOT NULL,
    provider             VARCHAR(16)   NOT NULL,
    account_id           VARCHAR(64)   NOT NULL DEFAULT '',
    connection_id        VARCHAR(128)  NOT NULL DEFAULT '',
    project_id           VARCHAR(128)  NOT NULL DEFAULT '',
    project_name         VARCHAR(64)   NOT NULL DEFAULT '',
    resource_id          VARCHAR(128)  NOT NULL DEFAULT '',
    provider_resource_id VARCHAR(1024) NOT NULL DEFAULT '',
    resource_type        VARCHAR(64)   NOT NULL DEFAULT '',
    service_name         VARCHAR(128)  NOT NULL DEFAULT '',
    cost_minor           BIGINT        NOT NULL,
    currency             CHAR(3)       NOT NULL,
    export_source        VARCHAR(32)   NOT NULL,
    last_billing_export_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, id),
    CHECK (provider IN ('AWS', 'GCP')),
    CHECK (currency ~ '^[A-Z]{3}$'),
    CHECK (export_source IN ('AWS_COST_AND_USAGE_REPORT', 'GCP_BILLING_EXPORT'))
);

CREATE INDEX IF NOT EXISTS idx_cloud_cost_records_tenant_date_provider
    ON cost_allocation.cloud_cost_records (tenant_id, usage_date, provider);

CREATE TABLE IF NOT EXISTS cost_allocation.cloud_budgets (
    tenant_id             VARCHAR(128) NOT NULL,
    id                    VARCHAR(128) NOT NULL,
    name                  VARCHAR(64)  NOT NULL,
    scope_type            VARCHAR(32)  NOT NULL,
    scope_id              VARCHAR(128) NOT NULL DEFAULT '',
    amount_minor          BIGINT       NOT NULL,
    currency              CHAR(3)      NOT NULL,
    period                VARCHAR(16)  NOT NULL,
    thresholds            JSONB        NOT NULL DEFAULT '[]'::jsonb,
    notification_channels JSONB        NOT NULL DEFAULT '[]'::jsonb,
    status                VARCHAR(16)  NOT NULL DEFAULT 'OK',
    current_spend_minor   BIGINT       NOT NULL DEFAULT 0,
    last_evaluated_at     TIMESTAMPTZ,
    version               BIGINT       NOT NULL DEFAULT 1,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, name),
    CHECK (scope_type IN ('TENANT', 'PROVIDER', 'ACCOUNT', 'PROJECT', 'ENVIRONMENT')),
    CHECK (period IN ('MONTHLY', 'QUARTERLY', 'YEARLY')),
    CHECK (status IN ('OK', 'WARNING', 'EXCEEDED')),
    CHECK (amount_minor >= 0),
    CHECK (currency ~ '^[A-Z]{3}$'),
    CHECK (version >= 1)
);

ALTER TABLE cost_allocation.cloud_cost_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE cost_allocation.cloud_cost_records FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON cost_allocation.cloud_cost_records;
CREATE POLICY tenant_isolation ON cost_allocation.cloud_cost_records
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE cost_allocation.cloud_budgets ENABLE ROW LEVEL SECURITY;
ALTER TABLE cost_allocation.cloud_budgets FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON cost_allocation.cloud_budgets;
CREATE POLICY tenant_isolation ON cost_allocation.cloud_budgets
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

GRANT USAGE ON SCHEMA cost_allocation TO svc_cost_allocation, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON cost_allocation.cloud_cost_records TO svc_cost_allocation;
GRANT SELECT, INSERT, UPDATE, DELETE ON cost_allocation.cloud_budgets TO svc_cost_allocation;
GRANT SELECT ON cost_allocation.cloud_cost_records TO svc_platform_worker;
GRANT SELECT ON cost_allocation.cloud_budgets TO svc_platform_worker;
