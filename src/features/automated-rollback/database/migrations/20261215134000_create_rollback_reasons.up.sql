-- migration:      20261215134000
-- description:    create automated_rollback.rollback_reasons, the global reference list of standard rollback reasons
-- author:         platform-core
-- date:           2026-12-15T13:40:00Z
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

CREATE TABLE IF NOT EXISTS automated_rollback.rollback_reasons (
    code VARCHAR(64) NOT NULL,
    display_name VARCHAR(128) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    default_mode VARCHAR(32) NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 0,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT rollback_reasons_pkey PRIMARY KEY (code),
    CONSTRAINT rb_reasons_code_ck CHECK (code ~ '^[a-z][a-z0-9_]{0,63}$'),
    CONSTRAINT rb_reasons_name_ck CHECK (display_name <> '' AND display_name = btrim(display_name)),
    CONSTRAINT rb_reasons_mode_ck CHECK (default_mode IN ('CANARY_ABORT', 'POST_PROMOTION'))
);
