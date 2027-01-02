SELECT tbl AS missing_table
FROM unnest(ARRAY[
    'centralized_observability.saved_views'
]) AS tbl
WHERE to_regclass(tbl) IS NULL;
