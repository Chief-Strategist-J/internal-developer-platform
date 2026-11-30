SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP TABLE IF EXISTS environment_management.project_onboarding_transitions;
DROP TABLE IF EXISTS environment_management.tenant_projects;
DROP SCHEMA IF EXISTS environment_management CASCADE;
