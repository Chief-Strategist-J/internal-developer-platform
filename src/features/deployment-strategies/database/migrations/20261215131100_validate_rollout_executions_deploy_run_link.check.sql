SELECT c AS missing_object
FROM unnest(ARRAY['ds_exec_deploy_run_fmt_ck']) AS c
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE pg_constraint.conname = c
      AND pg_constraint.convalidated
);
