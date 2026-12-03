SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP TABLE IF EXISTS environment_management.retired_project_ids;
DROP TABLE IF EXISTS environment_management.access_requests;
DROP TABLE IF EXISTS environment_management.promotions;
DROP TABLE IF EXISTS environment_management.cross_env_flows;
DROP TABLE IF EXISTS environment_management.ephemeral_previews;
DROP TABLE IF EXISTS environment_management.environments;
DROP TABLE IF EXISTS environment_management.env_types;
DROP TABLE IF EXISTS environment_management.env_classes;
