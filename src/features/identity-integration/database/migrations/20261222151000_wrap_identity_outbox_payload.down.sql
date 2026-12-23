SET lock_timeout = '3s';
SET statement_timeout = '10s';

UPDATE identity_integration.identity_outbox
SET payload = payload::json ->> 'userId'
WHERE published = FALSE AND payload LIKE '{"userId"%';
