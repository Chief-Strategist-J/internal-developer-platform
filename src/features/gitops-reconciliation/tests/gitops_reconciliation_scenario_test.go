package tests

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/domain/rules"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/adapters"
	gitopsService "internal-developer-platform/src/features/gitops-reconciliation/internal/service"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

func TestGitOpsReconciliationAdversarialIdempotentReplay(t *testing.T) {
	store := adapters.NewPostgresGitOpsRepositoryAdapter(openDatabase(t))
	argo := newHTTPArgoAdapter(t)
	svc := gitopsService.NewGitOpsReconciliationService(store, argo)

	cmd := contracts.SyncCommand{
		ID:                 unique("rec-replay"),
		TenantID:           unique("tenant-scen"),
		ServiceID:          "svc-billing",
		AppName:            "billing-dev",
		TargetRevision:     "rev-101",
		ProjectEnforcesSig: true,
		CommitSigned:       true,
		AllowedSigningKey:  true,
		RoleReviewed:       true,
		InAllowWindow:      true,
		IdempotencyKey:     unique("idem-replay"),
	}

	first, err := svc.TriggerReconciliation(context.Background(), cmd)
	if err != nil {
		t.Fatalf("first reconciliation failed: %v", err)
	}
	if first.Reconciliation.SyncPhase != contracts.SyncPhaseSynced {
		t.Fatalf("expected SyncPhaseSynced, got %s", first.Reconciliation.SyncPhase)
	}

	second, err := svc.TriggerReconciliation(context.Background(), cmd)
	if err != nil {
		t.Fatalf("idempotent replay failed: %v", err)
	}
	if second.Message != "idempotent replay" {
		t.Fatalf("expected idempotent replay message, got %q", second.Message)
	}
}

func TestGitOpsReconciliationAdversarialStaleCASConflict(t *testing.T) {
	store := adapters.NewPostgresGitOpsRepositoryAdapter(openDatabase(t))
	now := time.Now().UTC()

	rec := contracts.ReconciliationRecord{
		ID:             unique("rec-cas"),
		TenantID:       unique("tenant-cas"),
		ServiceID:      "svc-cas",
		AppName:        "cas-dev",
		TargetRevision: "rev-1",
		SyncPhase:      contracts.SyncPhasePending,
		HealthStatus:   contracts.HealthStatusProgressing,
		IdempotencyKey: unique("idem-cas"),
		Version:        1,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := store.Save(context.Background(), rec); err != nil {
		t.Fatalf("failed to seed record: %v", err)
	}

	// Update is compare-and-swap on the version the caller last read; the store then moves it to 2.
	if err := store.Update(context.Background(), rec); err != nil {
		t.Fatalf("expected update at the stored version to succeed: %v", err)
	}

	stale := rec
	err := store.Update(context.Background(), stale)
	if err == nil {
		t.Fatal("expected stale CAS update to return conflict error")
	}
	if !errors.IsConflictError(err) {
		t.Fatalf("expected ConflictError, got %T: %v", err, err)
	}
}

func TestGitOpsReconciliationAdversarialEdgeCases(t *testing.T) {
	server, _, cleanup := setupE2EGitOpsServer(t)
	defer cleanup()

	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{
			name:       "missing required fields returns 400",
			method:     http.MethodPost,
			path:       constants.EndpointReconciliations,
			body:       `{"appName":""}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "non-existent reconciliation returns 404",
			method:     http.MethodGet,
			path:       constants.EndpointReconciliationsPrefix + "does-not-exist",
			body:       "",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "non-existent drift diff returns 404",
			method:     http.MethodGet,
			path:       constants.EndpointReconciliationsPrefix + "does-not-exist/diff",
			body:       "",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "unknown field in secret config returns 400",
			method:     http.MethodPut,
			path:       constants.EndpointGitOpsSecretsConfig,
			body:       `{"tenantId":"t1","mechanism":"SEALED_SECRETS","unexpectedField":"bad"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "malformed webhook payload returns 400",
			method:     http.MethodPost,
			path:       constants.EndpointGitOpsWebhook,
			body:       `{"repositoryUrl":""}`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var reader *bytes.Reader
			if tc.body != "" {
				reader = bytes.NewReader([]byte(tc.body))
			} else {
				reader = bytes.NewReader(nil)
			}
			req := httptest.NewRequest(tc.method, tc.path, reader)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(constants.HeaderXTenantID, "tenant-edge")
			if tc.path == constants.EndpointGitOpsWebhook {
				req.Header.Set("X-GitOps-Timestamp", time.Now().UTC().Format(time.RFC3339))
				mac := hmac.New(sha256.New, []byte(e2eWebhookSecret))
				_, _ = mac.Write([]byte(tc.body))
				req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
			}

			rr := httptest.NewRecorder()
			middlewaretest.As(server).ServeHTTP(rr, req)

			if rr.Code != tc.wantStatus {
				t.Fatalf("%s: expected status %d, got %d (%s)", tc.name, tc.wantStatus, rr.Code, strings.TrimSpace(rr.Body.String()))
			}
		})
	}
}

func TestGitOpsReconciliationGuardrailBlocksClusterScopedResource(t *testing.T) {
	if err := rules.ValidateTenantProjectGuardrails(true, "ClusterRole"); err == nil {
		t.Fatal("expected guardrail to reject ClusterRole in tenant-scoped project")
	}
}
