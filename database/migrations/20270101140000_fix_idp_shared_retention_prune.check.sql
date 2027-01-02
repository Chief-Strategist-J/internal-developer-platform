SELECT p.proname FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
WHERE n.nspname = 'platform' AND p.proname = 'prune_expired_records' AND p.prosrc LIKE '%digest_quarantines%';
