SELECT t.name AS violation
FROM (VALUES ('identity_member_settings'), ('identity_member_photos')) AS t(name)
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.tables
    WHERE table_schema = 'identity_integration' AND table_name = t.name
);
