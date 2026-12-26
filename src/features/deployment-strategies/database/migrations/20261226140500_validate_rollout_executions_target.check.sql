SELECT con AS unvalidated_constraint
FROM unnest(ARRAY['ds_exec_app_fmt_ck','ds_exec_environment_ck']) AS con
WHERE NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = con AND convalidated);
