SELECT 'do_app_deployments_status_ck not validated' AS violation
WHERE NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'do_app_deployments_status_ck' AND convalidated);
