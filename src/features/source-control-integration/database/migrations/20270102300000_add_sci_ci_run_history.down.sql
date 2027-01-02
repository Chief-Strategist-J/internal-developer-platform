DROP TRIGGER IF EXISTS ci_runs_record_history ON source_control_integration.ci_runs;
DROP FUNCTION IF EXISTS source_control_integration.ci_runs_record_history();
ALTER TABLE source_control_integration.ci_runs DROP COLUMN IF EXISTS history;
