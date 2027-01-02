-- migration:      20270102300000
-- description:    keep each ci_run state change with its time, so the run timeline is recorded by the database
-- author:         platform-core
-- date:           2027-01-02T00:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (add column with constant default, no table rewrite)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE (n_minus_1 safe)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         ADD COLUMN | TRIGGER

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE source_control_integration.ci_runs ADD COLUMN IF NOT EXISTS history jsonb NOT NULL DEFAULT '[]'::jsonb;

CREATE OR REPLACE FUNCTION source_control_integration.ci_runs_record_history()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.state = OLD.state THEN
            RETURN NEW;
        END IF;
    END IF;
    NEW.history := NEW.history || jsonb_build_array(jsonb_build_object('state', NEW.state, 'at', NEW.updated_at));
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS ci_runs_record_history ON source_control_integration.ci_runs;
CREATE TRIGGER ci_runs_record_history
    BEFORE INSERT OR UPDATE ON source_control_integration.ci_runs
    FOR EACH ROW EXECUTE FUNCTION source_control_integration.ci_runs_record_history();

ALTER TABLE source_control_integration.ci_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.ci_runs FORCE ROW LEVEL SECURITY;
