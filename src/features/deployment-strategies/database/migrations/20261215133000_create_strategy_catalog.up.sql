-- migration:      20261215133000
-- description:    create deployment_strategies.strategy_catalog, the global reference list of standard strategies and their parameters
-- author:         platform-core
-- date:           2026-12-15T13:30:00Z
-- reversible:     YES
-- lock_impact:    NONE (new table)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | CHECK

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS deployment_strategies.strategy_catalog (
    key VARCHAR(64) NOT NULL,
    display_name VARCHAR(128) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    plan_strategy_type VARCHAR(32),
    parameters JSONB NOT NULL DEFAULT '{}'::jsonb,
    sort_order INTEGER NOT NULL DEFAULT 0,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT strategy_catalog_pkey PRIMARY KEY (key),
    CONSTRAINT ds_catalog_key_ck CHECK (key ~ '^[a-z][a-z0-9-]{0,63}$'),
    CONSTRAINT ds_catalog_name_ck CHECK (display_name <> '' AND display_name = btrim(display_name)),
    CONSTRAINT ds_catalog_plan_type_ck CHECK (plan_strategy_type IS NULL OR plan_strategy_type IN ('CANARY', 'BLUE_GREEN', 'PROGRESSIVE_MESH')),
    CONSTRAINT ds_catalog_params_ck CHECK (jsonb_typeof(parameters) = 'object')
);
