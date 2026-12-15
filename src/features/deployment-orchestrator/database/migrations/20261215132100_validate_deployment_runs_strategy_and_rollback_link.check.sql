SELECT c AS missing_object
FROM unnest(ARRAY['do_runs_strategy_id_ck', 'do_runs_rb_from_fmt_ck', 'do_runs_rb_reason_len_ck']) AS c
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE pg_constraint.conname = c
      AND pg_constraint.convalidated
);
