SELECT tbl AS missing_table
FROM unnest(ARRAY[
    'centralized_observability.overview_settings',
    'centralized_observability.daily_uptime_rollups'
]) AS tbl
WHERE to_regclass(tbl) IS NULL;
