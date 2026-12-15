SELECT c AS missing_object
FROM unnest(ARRAY['do_runs_build_mode_ck', 'do_runs_digest_sha256_ck', 'do_runs_build_provider_ck']) AS c
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE pg_constraint.conname = c
      AND pg_constraint.convalidated
);
