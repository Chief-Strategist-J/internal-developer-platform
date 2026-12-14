SELECT tbl AS missing_table
FROM unnest(ARRAY[
    'source_control_integration.tenant_ref',
    'source_control_integration.connections',
    'source_control_integration.repositories',
    'source_control_integration.ci_bindings',
    'source_control_integration.ci_runs',
    'source_control_integration.operation_ledger',
    'source_control_integration.external_id_map',
    'source_control_integration.webhook_inbox',
    'source_control_integration.source_control_outbox'
]) AS tbl
WHERE to_regclass(tbl) IS NULL;
