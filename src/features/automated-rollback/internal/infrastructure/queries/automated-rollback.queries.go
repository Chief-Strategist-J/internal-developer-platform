/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK SQL & PROMQL QUERIES (V.3 role 12, D-01, G-09)

1. Purpose:
   - Centralizes every SQL statement and PromQL query template for schema automated_rollback.
   - Enforces tenant_id scoping, optimistic version CAS, and transactional outbox writes.
2. Invariants:
   - Zero SQL or PromQL queries may exist outside internal/infrastructure/queries/ and database/.
   - Zero inline comments below this header.
*/

package queries

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
)

const (
	PromQLCanaryRPSTemplate = `sum(rate(http_requests_total{tenant="%s",service="%s",rollout="%s",track="canary"}[1m]))`

	QueryUpsertTenantRef = `
INSERT INTO automated_rollback.tenant_ref (tenant_id, status, updated_at)
VALUES ($1, 'ACTIVE', NOW())
ON CONFLICT (tenant_id) DO NOTHING;`

	QueryInsertRollbackEvent = `
INSERT INTO automated_rollback.rollback_events (
    tenant_id, id, public_id, service_name, rollout_id, aborted_sha, target_sha, mode, status,
    reason, revert_pr_url, argocd_synced_sha, quarantined_pod, forensic_bundle_ref,
    correlation_id, version, created_at, updated_at,
    page_outcome, outcome, stable_at, git_synced_at, outcome_at, deploy_run_id, image_digest
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25);`

	QueryGetRollbackByPublicID = `
SELECT id, public_id, tenant_id, service_name, rollout_id, aborted_sha, target_sha, mode, status,
       reason, revert_pr_url, argocd_synced_sha, quarantined_pod, forensic_bundle_ref,
       correlation_id, version, created_at, updated_at, page_outcome, outcome, stable_at, git_synced_at, outcome_at,
       deploy_run_id, image_digest
FROM automated_rollback.rollback_events
WHERE tenant_id = $1 AND public_id = $2;`

	QueryListRollbacksByTenant = `
SELECT id, public_id, tenant_id, service_name, rollout_id, aborted_sha, target_sha, mode, status,
       reason, revert_pr_url, argocd_synced_sha, quarantined_pod, forensic_bundle_ref,
       correlation_id, version, created_at, updated_at, page_outcome, outcome, stable_at, git_synced_at, outcome_at,
       deploy_run_id, image_digest
FROM automated_rollback.rollback_events
WHERE tenant_id = $1
ORDER BY created_at DESC, id DESC;`

	QueryPageRollbacksByTenant = `
SELECT id, public_id, tenant_id, service_name, rollout_id, aborted_sha, target_sha, mode, status,
       reason, revert_pr_url, argocd_synced_sha, quarantined_pod, forensic_bundle_ref,
       correlation_id, version, created_at, updated_at, page_outcome, outcome, stable_at, git_synced_at, outcome_at,
       deploy_run_id, image_digest
FROM automated_rollback.rollback_events
WHERE tenant_id = $1 AND ($2 = '' OR (created_at, id) < (SELECT created_at, id FROM automated_rollback.rollback_events WHERE tenant_id = $1 AND public_id = $2))
ORDER BY created_at DESC, id DESC
LIMIT $3;`

	QueryUpdateRollbackStatusCAS = `
UPDATE automated_rollback.rollback_events
SET status = $1,
    revert_pr_url = $2,
    argocd_synced_sha = $3,
    quarantined_pod = $4,
    forensic_bundle_ref = $5,
    page_outcome = $9,
    outcome = $10,
    stable_at = $11,
    git_synced_at = $12,
    outcome_at = $13,
    version = version + 1,
    updated_at = NOW()
WHERE tenant_id = $6 AND id = $7 AND version = $8;`

	QueryGetServiceFreeze = `
SELECT id, tenant_id, service_name, frozen_until_new_sha, last_rolled_back_sha, rolled_back_shas,
       rollback_count_in_window, window_started_at, breaker_state, last_reset_by, last_reset_reason,
       correlation_id, version, created_at, updated_at
FROM automated_rollback.service_freezes
WHERE tenant_id = $1 AND service_name = $2;`

	QueryInsertServiceFreeze = `
INSERT INTO automated_rollback.service_freezes (
    tenant_id, id, service_name, frozen_until_new_sha, last_rolled_back_sha, rolled_back_shas,
    rollback_count_in_window, window_started_at, breaker_state, last_reset_by, last_reset_reason,
    correlation_id, version, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15);`

	QueryUpdateServiceFreezeCAS = `
UPDATE automated_rollback.service_freezes
SET frozen_until_new_sha = $1,
    last_rolled_back_sha = $2,
    rolled_back_shas = $3,
    rollback_count_in_window = $4,
    window_started_at = $5,
    breaker_state = $6,
    last_reset_by = $7,
    last_reset_reason = $8,
    version = version + 1,
    updated_at = $9
WHERE tenant_id = $10 AND id = $11 AND version = $12;`

	QueryInsertOutboxEvent = `
INSERT INTO automated_rollback.outbox (id, tenant_id, aggregate_id, event_type, payload, occurred_at)
VALUES ($1, $2, $3, $4, $5, NOW());`

	TestQuerySetServiceRole      = `SET LOCAL ROLE svc_automated_rollback;`
	TestQuerySetTenantSession    = `SELECT set_config('app.current_tenant_id', $1, true);`
	TestQuerySetPlatformScope    = `SELECT set_config('app.statement_scope', 'platform', true);`
	TestQueryCountRollbackEvents = `SELECT COUNT(*) FROM automated_rollback.rollback_events;`
	TestQueryCountServiceFreezes = `SELECT COUNT(*) FROM automated_rollback.service_freezes;`
	TestQueryCountOutboxEvents   = `SELECT COUNT(*) FROM automated_rollback.outbox;`
	TestQueryDeleteRollbackEvent = `DELETE FROM automated_rollback.rollback_events;`
	TestQueryUpdateEventPublicID = `UPDATE automated_rollback.rollback_events SET public_id = $1 WHERE id = $2;`
	TestQueryUpdateEventTenantID = `UPDATE automated_rollback.rollback_events SET tenant_id = $1 WHERE id = $2;`
	TestQueryInsertInvalidEvent  = `INSERT INTO automated_rollback.rollback_events (tenant_id, id, public_id, service_name, rollout_id, aborted_sha, target_sha, mode, status, reason) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);`
)

const (
	TempoSearchPath           = "/api/search"
	TempoServiceTagKey        = "service.name"
	PprofProfilePath          = "/debug/pprof/profile"
	PprofHeapPath             = "/debug/pprof/heap"
	PeerServicePlaceholder    = "{service}"
	PeerDependencyPlaceholder = "{dependency}"
	PeerTenantPlaceholder     = "{tenant}"
)

func BuildTempoSearchQuery(serviceName string, now time.Time, lookback time.Duration) string {
	q := url.Values{}
	q.Set("tags", TempoServiceTagKey+"="+serviceName)
	q.Set("start", strconv.FormatInt(now.Add(-lookback).Unix(), 10))
	q.Set("end", strconv.FormatInt(now.Unix(), 10))
	return q.Encode()
}

const (
	QuarantinePolicyNamePrefix = "idp-quarantine-"
	LabelValueMaxLength        = 63
)

func BuildQuarantinePolicyName(podName string) string {
	return QuarantinePolicyNamePrefix + podName
}

func BuildPprofURL(podIP string, port int, artifact contracts.ForensicArtifact, seconds int) (string, error) {
	host := net.JoinHostPort(podIP, strconv.Itoa(port))
	if net.ParseIP(podIP) == nil {
		return "", fmt.Errorf("pod ip %q is not an IP address", podIP)
	}
	if artifact == contracts.ForensicArtifactHeapDump {
		return "http://" + host + PprofHeapPath, nil
	}
	return "http://" + host + PprofProfilePath + "?seconds=" + strconv.Itoa(seconds), nil
}

func BuildPeerErrorQuery(template, tenantID, dependency, excludeService string) string {
	replacer := strings.NewReplacer(PeerTenantPlaceholder, tenantID, PeerDependencyPlaceholder, dependency, PeerServicePlaceholder, excludeService)
	return url.QueryEscape(replacer.Replace(template))
}

func BuildCanaryRPSQuery(tenantID, serviceName, rolloutID string) string {
	return url.QueryEscape(fmt.Sprintf(PromQLCanaryRPSTemplate, tenantID, serviceName, rolloutID))
}
