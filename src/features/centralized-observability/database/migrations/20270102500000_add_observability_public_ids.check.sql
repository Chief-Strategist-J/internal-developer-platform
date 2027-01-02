SELECT tbl AS missing_column
FROM unnest(ARRAY['probe_regions', 'status_pages', 'status_page_share_links']) AS tbl
WHERE NOT EXISTS (SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'centralized_observability' AND table_name = tbl AND column_name = 'public_id');
