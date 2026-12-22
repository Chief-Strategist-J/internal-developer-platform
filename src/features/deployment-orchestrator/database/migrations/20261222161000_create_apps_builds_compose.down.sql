SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS deployment_orchestrator.async_operations;
DROP TABLE IF EXISTS deployment_orchestrator.compose_projects;
DROP TABLE IF EXISTS deployment_orchestrator.deployment_events;
DROP TABLE IF EXISTS deployment_orchestrator.execution_logs;
DROP TABLE IF EXISTS deployment_orchestrator.application_deployments;
DROP TABLE IF EXISTS deployment_orchestrator.build_artifacts;
DROP TABLE IF EXISTS deployment_orchestrator.builds;
DROP TABLE IF EXISTS deployment_orchestrator.app_storage_volumes;
DROP TABLE IF EXISTS deployment_orchestrator.app_environments;
DROP TABLE IF EXISTS deployment_orchestrator.applications;
