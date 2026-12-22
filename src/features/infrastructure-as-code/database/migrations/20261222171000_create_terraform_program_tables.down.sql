SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS infrastructure_as_code.infrastructure_targets;
DROP TABLE IF EXISTS infrastructure_as_code.drift_reports;
DROP TABLE IF EXISTS infrastructure_as_code.terraform_program_runs;
DROP TABLE IF EXISTS infrastructure_as_code.terraform_plans;
DROP TABLE IF EXISTS infrastructure_as_code.workspace_variables;
DROP TABLE IF EXISTS infrastructure_as_code.terraform_workspaces;
DROP TABLE IF EXISTS infrastructure_as_code.infrastructure_environments;
DROP TABLE IF EXISTS infrastructure_as_code.infrastructure_projects;
DROP TABLE IF EXISTS infrastructure_as_code.infrastructure_templates;
DROP TABLE IF EXISTS infrastructure_as_code.terraform_modules;
DROP TABLE IF EXISTS infrastructure_as_code.cloud_connections;
