-- migration:      20261224120000
-- description:    remove the publish attempt counters
-- author:         platform-core
-- date:           2026-12-24T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         DROP COLUMN

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE cost_allocation.outbox DROP COLUMN IF EXISTS attempts;
ALTER TABLE environment_management.outbox DROP COLUMN IF EXISTS attempts;
ALTER TABLE identity_integration.identity_outbox DROP COLUMN IF EXISTS attempts;
ALTER TABLE image_security.outbox DROP COLUMN IF EXISTS attempts;
ALTER TABLE incident_management.outbox DROP COLUMN IF EXISTS attempts;
ALTER TABLE kubernetes_workload_provisioning.cluster_outbox_events DROP COLUMN IF EXISTS attempts;
ALTER TABLE policy_as_code.outbox DROP COLUMN IF EXISTS attempts;
ALTER TABLE self_service_provisioning.outbox DROP COLUMN IF EXISTS attempts;
ALTER TABLE service_catalog.outbox DROP COLUMN IF EXISTS attempts;
ALTER TABLE service_templates.template_outbox_events DROP COLUMN IF EXISTS attempts;
ALTER TABLE slo_management.slo_outbox_events DROP COLUMN IF EXISTS attempts;
ALTER TABLE deployment_orchestrator.outbox DROP COLUMN IF EXISTS attempts;
DROP POLICY IF EXISTS do_outbox_tenant_isolation ON deployment_orchestrator.outbox;
CREATE POLICY do_outbox_tenant_isolation ON deployment_orchestrator.outbox
    USING ((tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')))
    WITH CHECK ((tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')));
CREATE OR REPLACE FUNCTION cost_allocation.outbox_guard_immutable()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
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
