SELECT tbl AS missing_table
FROM unnest(ARRAY[
    'centralized_observability.operation_resources',
    'centralized_observability.health_check_results'
]) AS tbl
WHERE to_regclass(tbl) IS NULL;
