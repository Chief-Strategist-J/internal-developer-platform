SELECT tbl AS missing_table
FROM unnest(ARRAY[
    'centralized_observability.tenant_ref',
    'centralized_observability.connections'
]) AS tbl
WHERE to_regclass(tbl) IS NULL;
