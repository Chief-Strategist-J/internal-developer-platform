SELECT 'centralized_observability.audit_outbox' AS missing_table
WHERE to_regclass('centralized_observability.audit_outbox') IS NULL;
