SELECT 'incident_management.oncall_settings.pagerduty_api_url' AS missing_column
WHERE NOT EXISTS (SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'incident_management' AND table_name = 'oncall_settings' AND column_name = 'pagerduty_api_url');
