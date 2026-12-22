SELECT 'unpublished identity_outbox payload is not a JSON object' AS violation
WHERE EXISTS (
    SELECT 1
    FROM identity_integration.identity_outbox
    WHERE published = FALSE AND payload NOT LIKE '{%'
);
