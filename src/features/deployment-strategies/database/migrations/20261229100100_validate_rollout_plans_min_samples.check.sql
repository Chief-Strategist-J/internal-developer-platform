SELECT 'ds_plans_min_samples_ck not validated' AS violation
WHERE NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'ds_plans_min_samples_ck' AND convalidated);
