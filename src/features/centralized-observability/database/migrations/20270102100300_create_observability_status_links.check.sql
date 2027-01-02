SELECT tbl AS missing_table
FROM unnest(ARRAY['centralized_observability.status_page_share_links']) AS tbl
WHERE to_regclass(tbl) IS NULL;
