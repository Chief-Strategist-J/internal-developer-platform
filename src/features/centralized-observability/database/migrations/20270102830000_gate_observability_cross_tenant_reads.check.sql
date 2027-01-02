SELECT policyname AS ungated_policy
FROM pg_policies
WHERE schemaname = 'centralized_observability'
  AND policyname IN ('status_page_share_links_resolve', 'check_defaults_worker')
  AND qual NOT LIKE '%pg_has_role%';
