SELECT t AS violation
FROM unnest(ARRAY['servers', 'apps', 'releases', 'outbox_events']) AS t
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'server_deployment' AND c.relname = t AND c.relrowsecurity AND c.relforcerowsecurity
);
