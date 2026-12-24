-- migration:      20261224120000
-- description:    count failed publishes so failing events cannot block newer ones
-- author:         platform-core
-- date:           2026-12-24T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         ADD COLUMN WITH CONSTANT DEFAULT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE cost_allocation.outbox ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
ALTER TABLE environment_management.outbox ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
ALTER TABLE identity_integration.identity_outbox ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
ALTER TABLE image_security.outbox ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
ALTER TABLE incident_management.outbox ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
ALTER TABLE kubernetes_workload_provisioning.cluster_outbox_events ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
ALTER TABLE policy_as_code.outbox ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
ALTER TABLE self_service_provisioning.outbox ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
ALTER TABLE service_catalog.outbox ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
ALTER TABLE service_templates.template_outbox_events ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
ALTER TABLE slo_management.slo_outbox_events ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
ALTER TABLE deployment_orchestrator.outbox ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
GRANT UPDATE (attempts) ON cost_allocation.outbox TO svc_cost_allocation, svc_platform_worker;
GRANT UPDATE (attempts) ON image_security.outbox TO svc_image_security, svc_platform_worker;
GRANT UPDATE (attempts) ON incident_management.outbox TO svc_incident_management_worker, svc_platform_worker;
GRANT UPDATE (attempts) ON service_templates.template_outbox_events TO svc_service_templates, svc_platform_worker;
GRANT UPDATE (attempts) ON slo_management.slo_outbox_events TO svc_slo_management, svc_platform_worker;
GRANT UPDATE (attempts) ON environment_management.outbox TO svc_environment_management, svc_outbox_relay;
GRANT UPDATE (attempts) ON identity_integration.identity_outbox TO svc_identity_integration, svc_platform_worker;
GRANT UPDATE (attempts) ON kubernetes_workload_provisioning.cluster_outbox_events TO svc_workload_provisioning, svc_platform_worker;
GRANT UPDATE (attempts) ON policy_as_code.outbox TO svc_policy_as_code, svc_platform_worker;
GRANT UPDATE (attempts) ON self_service_provisioning.outbox TO svc_self_service_provisioning, svc_platform_worker;
GRANT UPDATE (attempts) ON service_catalog.outbox TO svc_service_catalog, svc_platform_worker;
GRANT UPDATE (attempts) ON deployment_orchestrator.outbox TO svc_deployment_orchestrator, svc_platform_worker;
DROP POLICY IF EXISTS do_outbox_tenant_isolation ON deployment_orchestrator.outbox;
CREATE POLICY do_outbox_tenant_isolation ON deployment_orchestrator.outbox
    USING ((tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')) OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')))
    WITH CHECK ((tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')) OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')));
CREATE OR REPLACE FUNCTION cost_allocation.outbox_guard_immutable()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    IF TG_OP = 'UPDATE' AND to_jsonb(OLD)->>'published_at' IS NULL
        AND NEW.attempts = OLD.attempts + 1 AND (to_jsonb(NEW) - 'attempts') = (to_jsonb(OLD) - 'attempts') THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'cost_allocation.outbox is append-only; DELETE is forbidden';
    END IF;
    IF OLD.published_at IS NOT NULL THEN
        RAISE EXCEPTION 'cost_allocation.outbox event % already published and immutable', OLD.id;
    END IF;
    IF NEW.published_at IS NULL
        OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
        OR NEW.id IS DISTINCT FROM OLD.id
        OR NEW.aggregate_type IS DISTINCT FROM OLD.aggregate_type
        OR NEW.aggregate_id IS DISTINCT FROM OLD.aggregate_id
        OR NEW.event_type IS DISTINCT FROM OLD.event_type
        OR NEW.schema_version IS DISTINCT FROM OLD.schema_version
        OR NEW.payload_json IS DISTINCT FROM OLD.payload_json
        OR NEW.occurred_at IS DISTINCT FROM OLD.occurred_at THEN
        RAISE EXCEPTION 'only published_at may be set once on cost_allocation.outbox';
    END IF;
    RETURN NEW;
END;
$function$;
CREATE OR REPLACE FUNCTION image_security.outbox_guard_immutable()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    IF TG_OP = 'UPDATE' AND to_jsonb(OLD)->>'published_at' IS NULL
        AND NEW.attempts = OLD.attempts + 1 AND (to_jsonb(NEW) - 'attempts') = (to_jsonb(OLD) - 'attempts') THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'image_security.outbox is append-only; DELETE is forbidden';
    END IF;
    IF OLD.published_at IS NOT NULL THEN
        RAISE EXCEPTION 'image_security.outbox event % already published and immutable', OLD.id;
    END IF;
    IF NEW.published_at IS NULL
        OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
        OR NEW.id IS DISTINCT FROM OLD.id
        OR NEW.aggregate_type IS DISTINCT FROM OLD.aggregate_type
        OR NEW.aggregate_id IS DISTINCT FROM OLD.aggregate_id
        OR NEW.event_type IS DISTINCT FROM OLD.event_type
        OR NEW.schema_version IS DISTINCT FROM OLD.schema_version
        OR NEW.payload_json IS DISTINCT FROM OLD.payload_json
        OR NEW.occurred_at IS DISTINCT FROM OLD.occurred_at THEN
        RAISE EXCEPTION 'only published_at may be set once on image_security.outbox';
    END IF;
    RETURN NEW;
END;
$function$;
CREATE OR REPLACE FUNCTION incident_management.outbox_guard_immutable()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    IF TG_OP = 'UPDATE' AND to_jsonb(OLD)->>'published_at' IS NULL
        AND NEW.attempts = OLD.attempts + 1 AND (to_jsonb(NEW) - 'attempts') = (to_jsonb(OLD) - 'attempts') THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'incident_management.outbox is append-only; DELETE is forbidden';
    END IF;
    IF OLD.published_at IS NOT NULL THEN
        RAISE EXCEPTION 'incident_management.outbox event % already published and immutable', OLD.id;
    END IF;
    IF NEW.published_at IS NULL
        OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
        OR NEW.id IS DISTINCT FROM OLD.id
        OR NEW.aggregate_type IS DISTINCT FROM OLD.aggregate_type
        OR NEW.aggregate_id IS DISTINCT FROM OLD.aggregate_id
        OR NEW.event_type IS DISTINCT FROM OLD.event_type
        OR NEW.schema_version IS DISTINCT FROM OLD.schema_version
        OR NEW.payload_json IS DISTINCT FROM OLD.payload_json
        OR NEW.occurred_at IS DISTINCT FROM OLD.occurred_at THEN
        RAISE EXCEPTION 'only published_at may be set once on incident_management.outbox';
    END IF;
    RETURN NEW;
END;
$function$;
CREATE OR REPLACE FUNCTION service_templates.st_guard_outbox_immutable()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    IF TG_OP = 'UPDATE' AND to_jsonb(OLD)->>'published_at' IS NULL
        AND NEW.attempts = OLD.attempts + 1 AND (to_jsonb(NEW) - 'attempts') = (to_jsonb(OLD) - 'attempts') THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'service_templates.template_outbox_events is append-only; DELETE is forbidden';
    END IF;
    IF OLD.published_at IS NOT NULL THEN
        RAISE EXCEPTION 'outbox event % already published and immutable', OLD.id;
    END IF;
    IF NEW.published_at IS NULL
        OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
        OR NEW.id IS DISTINCT FROM OLD.id
        OR NEW.aggregate_type IS DISTINCT FROM OLD.aggregate_type
        OR NEW.aggregate_id IS DISTINCT FROM OLD.aggregate_id
        OR NEW.aggregate_version IS DISTINCT FROM OLD.aggregate_version
        OR NEW.event_type IS DISTINCT FROM OLD.event_type
        OR NEW.schema_version IS DISTINCT FROM OLD.schema_version
        OR NEW.payload_json IS DISTINCT FROM OLD.payload_json
        OR NEW.occurred_at IS DISTINCT FROM OLD.occurred_at THEN
        RAISE EXCEPTION 'only published_at may be set once on service_templates.template_outbox_events';
    END IF;
    RETURN NEW;
END;
$function$;
CREATE OR REPLACE FUNCTION slo_management.slo_guard_outbox_immutable()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    IF TG_OP = 'UPDATE' AND to_jsonb(OLD)->>'published_at' IS NULL
        AND NEW.attempts = OLD.attempts + 1 AND (to_jsonb(NEW) - 'attempts') = (to_jsonb(OLD) - 'attempts') THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'slo_management.slo_outbox_events is append-only; DELETE is forbidden';
    END IF;
    IF OLD.published_at IS NOT NULL THEN
        RAISE EXCEPTION 'outbox event % already published and immutable', OLD.id;
    END IF;
    IF NEW.published_at IS NULL
        OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
        OR NEW.id IS DISTINCT FROM OLD.id
        OR NEW.aggregate_type IS DISTINCT FROM OLD.aggregate_type
        OR NEW.aggregate_id IS DISTINCT FROM OLD.aggregate_id
        OR NEW.aggregate_version IS DISTINCT FROM OLD.aggregate_version
        OR NEW.event_type IS DISTINCT FROM OLD.event_type
        OR NEW.schema_version IS DISTINCT FROM OLD.schema_version
        OR NEW.payload_json IS DISTINCT FROM OLD.payload_json
        OR NEW.occurred_at IS DISTINCT FROM OLD.occurred_at THEN
        RAISE EXCEPTION 'only published_at may be set once on slo_management.slo_outbox_events';
    END IF;
    RETURN NEW;
END;
$function$;
