SELECT tbl AS missing_table
FROM unnest(ARRAY[
    'centralized_observability.alert_acknowledgements'
]) AS tbl
WHERE to_regclass(tbl) IS NULL;
