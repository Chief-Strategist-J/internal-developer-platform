-- migration:      20261228120010
-- description:    create mesh.platform_settings
-- author:         platform-core
-- date:           2026-12-28T12:00:00Z
-- reversible:     YES
-- lock_impact:    NONE (new object)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS mesh.platform_settings (
    singleton BOOLEAN NOT NULL DEFAULT true,
    request_timeout_seconds INTEGER NOT NULL,
    max_items INTEGER NOT NULL,
    default_window_seconds INTEGER NOT NULL,
    max_window_seconds INTEGER NOT NULL,
    window_choices_minutes INTEGER[] NOT NULL,
    updated_by VARCHAR(256) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT platform_settings_pk PRIMARY KEY (singleton),
    CONSTRAINT platform_settings_singleton_ck CHECK (singleton),
    CONSTRAINT platform_settings_positive_ck CHECK (request_timeout_seconds > 0 AND max_items > 0 AND default_window_seconds > 0),
    CONSTRAINT platform_settings_window_ck CHECK (default_window_seconds <= max_window_seconds),
    CONSTRAINT platform_settings_choices_ck CHECK (cardinality(window_choices_minutes) > 0)
);

CREATE OR REPLACE FUNCTION mesh.touch_row()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.version <> OLD.version + 1 THEN
            RAISE EXCEPTION USING ERRCODE = '40001', MESSAGE = 'version must increase by one';
        END IF;
        NEW.created_at := OLD.created_at;
    ELSE
        NEW.created_at := now();
    END IF;
    NEW.updated_at := now();
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS platform_settings_touch_trg ON mesh.platform_settings;
CREATE TRIGGER platform_settings_touch_trg
    BEFORE INSERT OR UPDATE ON mesh.platform_settings
    FOR EACH ROW EXECUTE FUNCTION mesh.touch_row();

REVOKE ALL ON mesh.platform_settings FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON mesh.platform_settings TO svc_mesh;
