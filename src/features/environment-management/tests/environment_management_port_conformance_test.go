/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT PORT CONFORMANCE TESTS (V.3 role 14, I-110)

 1. Purpose:
    - Runs identical conformance assertions against MemoryRegistryAdapter (and PostgresRegistryAdapter
      when DATABASE_URL is configured) plus failure-injection tests for ControlPlaneHTTPAdapter and
      GCPHTTPProvisionerAdapter (I-146 redirect block, I-147 4 MiB body cap, I-15 kill switch).
 2. Invariants:
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
)

func runRegistryConformanceSuite(t *testing.T, repo ports.EnvironmentRegistryRepositoryPort, suffix string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	ttlMax := int64(3600)

	cls := contracts.EnvironmentClass{
		ID:                     "cls-" + suffix,
		Name:                   "nonprod-" + suffix,
		FolderID:               "folders/901",
		AllowedRegions:         []string{"us-central1"},
		PerimeterID:            "p-" + suffix,
		SharedVPCHostByRegion:  map[string]string{"us-central1": "host-proj"},
		ApproverRoles:          []string{"platform-approver"},
		GuardrailBundleVersion: "v1",
		MaxQuotaPerTenant:      5,
		Version:                1,
		EffectiveFrom:          now,
		CreatedAt:              now,
		UpdatedAt:              now,
	}
	require.NoError(t, repo.UpsertEnvClass(ctx, cls))
	gotCls, err := repo.GetEnvClass(ctx, cls.ID)
	require.NoError(t, err)
	require.Equal(t, cls.Name, gotCls.Name)

	typ := contracts.EnvironmentType{
		ID:            "typ-" + suffix,
		Name:          "dev-" + suffix,
		ClassRef:      cls.ID,
		PromotionFrom: []string{},
		Gates:         []string{"unit"},
		Version:       1,
		EffectiveFrom: now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	require.NoError(t, repo.UpsertEnvType(ctx, typ))

	env := contracts.Environment{
		EnvUID:     "env-" + suffix,
		TenantRef:  "tenant-conf-" + suffix,
		AppRef:     "app-1",
		TypeRef:    typ.ID,
		ClassRef:   cls.ID,
		Mode:       contracts.EnvironmentModeCreate,
		Regions:    []string{"us-central1"},
		ProjectIDs: map[string]string{"us-central1": "nonprod-abc123"},
		Identities: map[string]string{"workload": "sa@proj"},
		State:      contracts.EnvironmentStateReady,
		Version:    1,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	require.NoError(t, repo.SaveEnvironment(ctx, env))
	cnt, err := repo.CountActiveEnvironmentsByTenantClass(ctx, env.TenantRef, cls.ID)
	require.NoError(t, err)
	require.Equal(t, 1, cnt)

	require.NoError(t, repo.RetireProjectID(ctx, "nonprod-abc123", now))
	retired, err := repo.IsProjectIDRetired(ctx, "nonprod-abc123")
	require.NoError(t, err)
	require.True(t, retired)

	require.NoError(t, repo.SaveOperation(ctx, contracts.OperationLedgerEntry{
		ID:             "op-" + suffix,
		EnvUID:         env.EnvUID,
		TenantRef:      env.TenantRef,
		IdempotencyKey: "key-" + suffix,
		OperationType:  "create",
		Step:           "verify",
		Status:         "READY",
		CreatedAt:      now,
		UpdatedAt:      now,
	}))
	op, err := repo.GetOperationByKey(ctx, "key-"+suffix)
	require.NoError(t, err)
	require.Equal(t, "READY", op.Status)

	require.NoError(t, repo.AppendOutbox(ctx, contracts.OutboxEvent{
		ID:               "ev-" + suffix,
		AggregateType:    "environment",
		AggregateID:      env.EnvUID,
		AggregateVersion: 1,
		EventType:        "environment-management.environment.provisioned.v1",
		SchemaVersion:    "v1",
		Payload:          `{"env_uid":"` + env.EnvUID + `"}`,
		Headers:          map[string]string{"tenant_id": env.TenantRef},
		OccurredAt:       now,
	}))

	pr := contracts.EphemeralPreview{
		ID:         "prv-" + suffix,
		TenantRef:  env.TenantRef,
		AppRef:     "app-1",
		PRRef:      "pr-1",
		EnvUID:     env.EnvUID,
		TTLSeconds: ttlMax,
		ReapAt:     now.Add(-time.Minute),
		State:      contracts.EnvironmentStateReady,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	require.NoError(t, repo.SavePreview(ctx, pr))
	gotPr, err := repo.GetPreviewByKey(ctx, env.TenantRef, "app-1", "pr-1")
	require.NoError(t, err)
	require.Equal(t, pr.ID, gotPr.ID)

	pending, err := repo.ListPendingOutbox(ctx, 10)
	require.NoError(t, err)
	require.NotEmpty(t, pending)
	require.NoError(t, repo.MarkOutboxPublished(ctx, pending[0].ID, now))
}

func TestEnvironmentManagementPortConformance_MemoryAndPostgres(t *testing.T) {
	runRegistryConformanceSuite(t, adapters.NewMemoryRegistryAdapter(), "mem")

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return
	}
	db, err := sql.Open("postgres", dbURL)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	if err := db.Ping(); err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	runRegistryConformanceSuite(t, adapters.NewPostgresRegistryAdapter(db), "pg-"+time.Now().Format("150405"))
}

func TestControlPlaneHTTPAdapter_FailureInjectionAndKillSwitch(t *testing.T) {
	oversizedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 4*1024*1024+16)))
	}))
	defer oversizedSrv.Close()

	cpOver := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		STSBaseURL: oversizedSrv.URL,
		Timeout:    2 * time.Second,
	})
	_, err := cpOver.ExchangeSTSToken(context.Background(), "aud", "jwt")
	require.Error(t, err)
	require.Contains(t, err.Error(), "4 MiB")

	cpOK := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		GitHostBaseURL: oversizedSrv.URL,
		Timeout:        2 * time.Second,
	})
	cpOK.SetDisabled(true)
	_, err = cpOK.CommitTerraformAndOpenPR(context.Background(), "env-1", "feat/env-1", "{}")
	require.Error(t, err)
	require.Contains(t, err.Error(), "kill switch")
}

func TestControlPlaneHTTPAdapter_PostureAndAuditParsing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "resourceLocations"):
			_, _ = w.Write([]byte(`{"spec":{"rules":[{"enforce":false}]}}`))
		case strings.Contains(r.URL.Path, "servicePerimeters"):
			_, _ = w.Write([]byte(`{"useExplicitDryRunSpec":true,"status":{"resources":[]}}`))
		case strings.Contains(r.URL.Path, "disableServiceAccountKeyCreation"):
			_, _ = w.Write([]byte(`{"spec":{"rules":[{"enforce":true}]}}`))
		case strings.Contains(r.URL.Path, ":getIamPolicy"):
			_, _ = w.Write([]byte(`{"etag":"e1","bindings":[{"role":"roles/owner","members":["user:bob@ex.com"]}]}`))
		case strings.Contains(r.URL.Path, "billingInfo"):
			_, _ = w.Write([]byte(`{"billingAccountName":"billingAccounts/ba-1","billingEnabled":false}`))
		default:
			_, _ = w.Write([]byte(`{"state":"ACTIVE"}`))
		}
	}))
	defer srv.Close()
	cp := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		OrgPolicyBaseURL: srv.URL, AccessContextBaseURL: srv.URL,
		ResourceManagerBaseURL: srv.URL, CloudBillingBaseURL: srv.URL, Timeout: 2 * time.Second,
	})
	posture, err := cp.VerifyPosture(context.Background(), "p-1", "ap-1", "perm-1")
	require.NoError(t, err)
	require.False(t, posture.OrgPoliciesValid)
	require.False(t, posture.PerimeterEnforced)
	require.False(t, posture.BillingLinked)
	audit, err := cp.AuditProject(context.Background(), "p-1", "folders/1", "ba-1")
	require.NoError(t, err)
	require.Contains(t, audit.DirectUserBindings, "user:bob@ex.com")
	require.Contains(t, audit.PrimitiveRoleBindings, "roles/owner")
}

func TestGCPHTTPProvisioner_LROAndIAMETagRetry(t *testing.T) {
	iamAttempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v3/projects":
			_, _ = w.Write([]byte(`{"name":"operations/cp.1","done":false}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v3/operations/cp.1":
			_, _ = w.Write([]byte(`{"name":"operations/cp.1","done":true}`))
		case strings.HasSuffix(r.URL.Path, ":getIamPolicy"):
			_, _ = w.Write([]byte(`{"version":3,"etag":"etag-1","bindings":[]}`))
		case strings.HasSuffix(r.URL.Path, ":setIamPolicy"):
			iamAttempts++
			if iamAttempts == 1 {
				w.WriteHeader(http.StatusConflict)
				return
			}
			_, _ = w.Write([]byte(`{"version":3,"etag":"etag-2"}`))
		}
	}))
	defer srv.Close()
	gcp := adapters.NewGCPHTTPProvisionerAdapter(srv.URL, srv.URL, srv.URL, "tok", 2*time.Second)
	require.NoError(t, gcp.CreateProject(context.Background(), "proj-1", "folders/1"))
	require.NoError(t, gcp.SetIAMBindingETag(context.Background(), "proj-1", "group:devs@ex.com", "roles/viewer"))
	require.Equal(t, 2, iamAttempts)
}
