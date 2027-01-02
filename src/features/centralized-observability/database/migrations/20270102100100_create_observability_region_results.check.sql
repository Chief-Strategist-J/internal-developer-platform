SELECT tbl AS missing_table
FROM unnest(ARRAY['centralized_observability.region_probe_results']) AS tbl
WHERE to_regclass(tbl) IS NULL;
