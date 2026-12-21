package tests

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	restv1 "internal-developer-platform/src/features/gitops-reconciliation/internal/api/rest/v1"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/domain/rules"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/service"
)

type MockFullArgoClient struct {
	apps map[string]bool
}

func NewMockFullArgoClient() *MockFullArgoClient {
	return &MockFullArgoClient{
		apps: make(map[string]bool),
	}
}

func (m *MockFullArgoClient) TriggerSync(ctx context.Context, appName string, revision string, prune bool, dryRun bool) (int, error) {
	return 2, nil
}

func (m *MockFullArgoClient) GetApplicationStatus(ctx context.Context, appName string) (contracts.SyncPhase, contracts.HealthStatus, string, error) {
	return contracts.SyncPhaseSynced, contracts.HealthStatusHealthy, "active-rev", nil
}

func (m *MockFullArgoClient) DiffManifests(ctx context.Context, appName string, revision string) ([]rules.ResourceManifest, rules.DriftReport, error) {
	manifests := []rules.ResourceManifest{
		{Kind: "Namespace", Name: appName, SyncWave: -1},
		{Kind: "ConfigMap", Name: appName + "-cfg", SyncWave: 0},
		{Kind: "Deployment", Name: appName, SyncWave: 1},
	}
	return manifests, rules.EvaluateDriftSeverity(0, 0), nil
}

func (m *MockFullArgoClient) GetDetailedDrift(ctx context.Context, appName string, revision string) (*contracts.DetailedDriftReport, error) {
	return &contracts.DetailedDriftReport{
		AppName:        appName,
		TargetRevision: revision,
		HasDrift:       true,
		Items: []contracts.ClassifiedDriftItem{
			{
				ResourceKind:     "Deployment",
				ResourceName:     appName,
				Namespace:        appName,
				Classification:   contracts.DriftTypeAModified,
				LiveValue:        "replicas: 4",
				DesiredValue:     "replicas: 2",
				FieldPath:        "spec.replicas",
				IsRuntimeIgnored: true,
			},
			{
				ResourceKind:     "ConfigMap",
				ResourceName:     appName + "-cfg",
				Namespace:        appName,
				Classification:   contracts.DriftTypeAModified,
				LiveValue:        "LOG_LEVEL=DEBUG",
				DesiredValue:     "LOG_LEVEL=INFO",
				FieldPath:        "data.LOG_LEVEL",
				IsRuntimeIgnored: false,
			},
		},
		TotalDriftCount: 2,
		IgnoredCount:    1,
		CanAutoSync:     false,
	}, nil
}

func (m *MockFullArgoClient) RefreshAppsForRepo(ctx context.Context, repoURL string, branch string) ([]string, error) {
	return []string{"payments-service-main"}, nil
}

func TestGitOpsWebhookHMACVerificationAndIngress(t *testing.T) {
	store := adapters.NewPostgresGitOpsRepositoryAdapter(openDatabase(t))
	argoClient := NewMockFullArgoClient()
	svc := service.NewGitOpsReconciliationService(store, argoClient)
	secret := "webhook-test-secret"
	apiCfg := config.DefaultAPIConfig()
	whCfg := contracts.WebhookConfig{
		Secret:               secret,
		ReplayWindow:         5 * time.Minute,
		InboxRetention:       10 * time.Minute,
		DefaultWebhookTenant: unique("tenant-wh"),
	}
	handler := restv1.NewGitOpsReconciliationHandlerWithConfig(svc, whCfg, apiCfg)
	router := restv1.NewGitOpsReconciliationRouterWithConfig(handler, nil, nil, apiCfg)

	mux := http.NewServeMux()
	router.RegisterRoutes(mux)

	webhookPayload := contracts.GitOpsWebhookPayload{
		RepositoryURL: "https://github.com/org/payments-service.git",
		Branch:        "main",
		CommitSHA:     "abc1234567890abcdef",
		Author:        "lead-architect",
		EventType:     "push",
	}

	payloadBytes, _ := json.Marshal(webhookPayload)
	freshTS := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/gitops", bytes.NewReader([]byte(`{invalid-json`)))
	req.Header.Set("Content-Type", "application/json")
	unsigned := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(unsigned, req)
	if unsigned.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 before JSON decode for unsigned webhook, got %d: %s", unsigned.Code, unsigned.Body.String())
	}
	if rules.VerifyWebhookHMAC(payloadBytes, "sha256=00", "") {
		t.Fatal("an empty secret must reject every signature")
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payloadBytes)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	missingTSReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/gitops", bytes.NewReader(payloadBytes))
	missingTSReq.Header.Set("Content-Type", "application/json")
	missingTSReq.Header.Set("X-Hub-Signature-256", sig)
	missingTSRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(missingTSRec, missingTSReq)
	if missingTSRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when webhook timestamp header is missing, got %d: %s", missingTSRec.Code, missingTSRec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/gitops", bytes.NewReader(payloadBytes))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", sig)
	req.Header.Set("X-GitOps-Timestamp", freshTS)
	w := httptest.NewRecorder()

	middlewaretest.As(mux).ServeHTTP(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted for valid webhook payload, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	data := resp["data"].(map[string]interface{})
	if !data["accepted"].(bool) {
		t.Fatalf("expected accepted=true")
	}

	replayReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/gitops", bytes.NewReader(payloadBytes))
	replayReq.Header.Set("Content-Type", "application/json")
	replayReq.Header.Set("X-Hub-Signature-256", sig)
	replayReq.Header.Set("X-GitOps-Timestamp", freshTS)
	replayRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(replayRec, replayReq)
	if replayRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 rejecting replayed webhook, got %d: %s", replayRec.Code, replayRec.Body.String())
	}

	staleReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/gitops", bytes.NewReader(payloadBytes))
	staleReq.Header.Set("Content-Type", "application/json")
	staleReq.Header.Set("X-Hub-Signature-256", sig)
	staleReq.Header.Set("X-GitOps-Timestamp", "1000000")
	staleRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(staleRec, staleReq)
	if staleRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 rejecting stale timestamp webhook, got %d: %s", staleRec.Code, staleRec.Body.String())
	}
}

func TestGitOpsWebhookRateLimit(t *testing.T) {
	store := adapters.NewPostgresGitOpsRepositoryAdapter(openDatabase(t))
	svc := service.NewGitOpsReconciliationService(store, NewMockFullArgoClient())
	apiCfg := config.DefaultAPIConfig()
	apiCfg.RateLimit.PreAuthRPS = 1
	apiCfg.RateLimit.PreAuthBurst = 1
	whCfg := contracts.WebhookConfig{Secret: "secret", ReplayWindow: 5 * time.Minute, DefaultWebhookTenant: unique("tenant-rl")}
	handler := restv1.NewGitOpsReconciliationHandlerWithConfig(svc, whCfg, apiCfg)
	router := restv1.NewGitOpsReconciliationRouterWithConfig(handler, nil, nil, apiCfg)
	mux := http.NewServeMux()
	router.RegisterRoutes(mux)

	body := []byte(`{"repositoryUrl":"https://github.com/org/app.git","branch":"main","commitSha":"abc123456"}`)
	mac := hmac.New(sha256.New, []byte("secret"))
	mac.Write(body)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)

	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/gitops", bytes.NewReader(body))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Hub-Signature-256", sig)
	req1.Header.Set("X-GitOps-Timestamp", ts)
	rec1 := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusAccepted {
		t.Fatalf("first request expected 202, got %d: %s", rec1.Code, rec1.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/gitops", bytes.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Hub-Signature-256", sig)
	req2.Header.Set("X-GitOps-Timestamp", ts)
	rec2 := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("second request expected 429 rate limited, got %d: %s", rec2.Code, rec2.Body.String())
	}
}

func TestGitOpsDriftInspectionEndpoint(t *testing.T) {
	ctx := context.Background()
	tenant := unique("tenant")
	recID := unique("rec-drift")
	store := adapters.NewPostgresGitOpsRepositoryAdapter(openDatabase(t))
	argoClient := NewMockFullArgoClient()
	svc := service.NewGitOpsReconciliationService(store, argoClient)

	cmd := contracts.SyncCommand{
		ID:                 recID,
		TenantID:           tenant,
		ServiceID:          "payments",
		AppName:            "payments-service",
		TargetRevision:     "v1.2.0",
		ProjectEnforcesSig: true,
		CommitSigned:       true,
		AllowedSigningKey:  true,
		RoleReviewed:       true,
		InAllowWindow:      true,
		IdempotencyKey:     unique("drift-key"),
	}

	res, err := svc.TriggerReconciliation(ctx, cmd)
	if err != nil {
		t.Fatalf("expected trigger to succeed, got %v", err)
	}

	handler := restv1.NewGitOpsReconciliationHandler(svc)
	router := restv1.NewGitOpsReconciliationRouter(handler, nil)
	mux := http.NewServeMux()
	router.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/reconciliations/"+recID+"/diff", nil)
	req.Header.Set("x-tenant-id", tenant)
	w := httptest.NewRecorder()

	middlewaretest.As(mux).ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for drift diff, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	data := resp["data"].(map[string]interface{})
	if !data["hasDrift"].(bool) {
		t.Fatalf("expected hasDrift=true")
	}
	if int(data["totalDriftCount"].(float64)) != 2 {
		t.Fatalf("expected totalDriftCount=2, got %v", data["totalDriftCount"])
	}
	if int(data["ignoredCount"].(float64)) != 1 {
		t.Fatalf("expected ignoredCount=1, got %v", data["ignoredCount"])
	}
	_ = res
}

func TestHMACVerificationLogic(t *testing.T) {
	secret := "super-secure-webhook-secret"
	payload := []byte(`{"repo":"test","branch":"main"}`)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	validSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if !rules.VerifyWebhookHMAC(payload, validSig, secret) {
		t.Fatalf("expected HMAC verification to pass for valid signature")
	}

	if rules.VerifyWebhookHMAC(payload, "sha256=invalid", secret) {
		t.Fatalf("expected HMAC verification to fail for invalid signature")
	}
}

func TestTenantGuardrailsPreventClusterScopedObjects(t *testing.T) {
	err := rules.ValidateTenantProjectGuardrails(true, "CustomResourceDefinition")
	if err == nil {
		t.Fatalf("expected error blocking CRD from tenant project")
	}

	err = rules.ValidateTenantProjectGuardrails(true, "ClusterRole")
	if err == nil {
		t.Fatalf("expected error blocking ClusterRole from tenant project")
	}

	err = rules.ValidateTenantProjectGuardrails(true, "Deployment")
	if err != nil {
		t.Fatalf("expected Deployment to be allowed, got: %v", err)
	}

	err = rules.ValidateTenantProjectGuardrails(false, "CustomResourceDefinition")
	if err != nil {
		t.Fatalf("expected platform-scoped project to allow CRD, got: %v", err)
	}
}
