SELECT 'ci_runs_record_history' AS missing_object
WHERE NOT EXISTS (
    SELECT 1 FROM pg_trigger
    WHERE tgname = 'ci_runs_record_history' AND tgrelid = 'source_control_integration.ci_runs'::regclass
)
UNION ALL
SELECT 'ci_runs.history'
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'source_control_integration' AND table_name = 'ci_runs' AND column_name = 'history'
);
