SELECT 'missing_append_only_trigger' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_trigger t
    JOIN pg_class c ON c.oid = t.tgrelid
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'identity_integration'
      AND c.relname = 'identity_audit_events'
      AND t.tgname = 'trg_identity_audit_append_only'
);
