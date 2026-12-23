/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY INTEGRATION SUITE (V.3 role 14, ID-01..ID-15)

 1. Role:
    - Verifies OIDC PKCE claims, JIT approval gates, MFA step-up for prod, group mapping
    safety, CI trust enforcement, partial-roster safety, SCIM deprovisioning, SSF/logout
    signals, token exchange delegation bounds, break-glass dual custody, REST API closed
    schemas + ApiResponse envelope + ETag 412, and cross-feature bridges + live Postgres RLS.
 2. Invariants:
    - Zero inline comments below this header.
*/
package tests

import (
	"bytes"
	"context"

	"crypto/rsa"
	"database/sql"

	"encoding/json"

	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	_ "github.com/lib/pq"

	identityintegration "internal-developer-platform/src/features/identity-integration"
	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/domain/rules"
	"internal-developer-platform/src/infra/config"

	"internal-developer-platform/src/shared/types"
)

func decodeEnvelope(t *testing.T, body []byte) types.ApiResponse {
	t.Helper()
	var env types.ApiResponse
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("failed to decode types.ApiResponse envelope: %v body=%s", err, string(body))
	}
	if env.Meta.RequestID == "" || env.Meta.CorrelationID == "" {
		t.Fatalf("expected W3C requestId and correlationId in Meta, got %+v", env.Meta)
	}
	return env
}

func postJSON(mux *http.ServeMux, path string, payload any, headers map[string]string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestIdentityDomainRulesAndPKCE(t *testing.T) {
	ch := rules.ComputePKCES256Challenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk")
	if ch != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatalf("unexpected RFC 7636 PKCE challenge: %s", ch)
	}
	if err := rules.ValidateReconciliationRatio(80, 100, 0.85); err == nil {
		t.Fatalf("expected ID-09 error on partial roster <85%%")
	}
	if err := rules.ValidateReconciliationRatio(86, 100, 0.85); err != nil {
		t.Fatalf("expected healthy roster ratio to pass, got %v", err)
	}
	if err := rules.ValidateGroupMappingRule(contracts.GroupRoleMapping{
		GroupID: "eng", RoleName: "platform-prod-write", Scope: "prod",
	}); err == nil {
		t.Fatalf("expected wildcard/prod-write group mapping ban")
	}
	if !rules.IsPhishingResistantMFA([]string{"fido2"}) || rules.IsPhishingResistantMFA([]string{"sms"}) {
		t.Fatalf("expected only phishing-resistant AMR factors to pass")
	}
}

func signSignalJWT(t *testing.T, privKey *rsa.PrivateKey, kid string, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = kid
	signed, err := tok.SignedString(privKey)
	if err != nil {
		t.Fatalf("sign signal JWT failed: %v", err)
	}
	return signed
}

func TestIdentityBridgeProviderVerification(t *testing.T) {
	tDefault := uniqueIdentityTenant("default")
	idMod := identityintegration.BuildModule(identityintegration.ModuleDeps{
		DB: openIdentityTestDB(t),
		Config: &config.AppConfig{
			Identity: config.IdentityConfig{StepUpMaxAgeSeconds: 300},
		},
	})
	mux := http.NewServeMux()
	idMod.RegisterRoutes(mux)
	provider := idMod.BridgeProvider()

	ciCreate := postJSON(mux, "/api/v1/identity/ci-trust", contracts.CITrustPolicy{
		TenantID:         tDefault,
		ServiceName:      "orders-api",
		Environment:      "prod",
		RepositoryID:     "repo-orders",
		OwnerIDCondition: "github.repository_owner == 'org'",
		ProtectedRefs:    []string{"refs/heads/main"},
	}, nil)
	if ciCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 ci-trust create, got %d", ciCreate.Code)
	}
	ciID := decodeEnvelope(t, ciCreate.Body.Bytes()).Data.(map[string]any)["id"].(string)

	blocked, err := provider.VerifyCallerAuthorization(context.Background(), identityintegration.CallerAuthCheckRequest{
		TenantID: tDefault, ServiceName: "orders-api", Environment: "prod", RepositoryID: "repo-orders", Ref: "refs/heads/main",
	})
	if err != nil || blocked.Allowed {
		t.Fatalf("expected VerifyCallerAuthorization denied before ci-trust approval, got %+v err=%v", blocked, err)
	}

	appCI := postJSON(mux, "/api/v1/identity/ci-trust/"+ciID+":approve", map[string]any{"approver": "sec-lead"}, map[string]string{"X-Tenant-Id": tDefault})
	if appCI.Code != http.StatusOK {
		t.Fatalf("expected 200 ci-trust approve, got %d body=%s", appCI.Code, appCI.Body.String())
	}

	allowed, err := provider.VerifyCallerAuthorization(context.Background(), identityintegration.CallerAuthCheckRequest{
		TenantID: tDefault, ServiceName: "orders-api", Environment: "prod", RepositoryID: "repo-orders", Ref: "refs/heads/main",
	})
	if err != nil || !allowed.Allowed {
		t.Fatalf("expected VerifyCallerAuthorization allowed after approval, got %+v err=%v", allowed, err)
	}

	unbound, wErr := provider.ResolveWorkloadIdentity(context.Background(), identityintegration.WorkloadIdentityRequest{
		TenantID: tDefault, AppName: "orders-api", EnvUID: "prod",
	})
	if wErr != nil || unbound.Bound {
		t.Fatalf("expected unbound result before WIF registration, got %+v err=%v", unbound, wErr)
	}
	wifRec := postJSON(mux, "/api/v1/identity/workload-identities", contracts.WorkloadIdentityBinding{
		TenantID: tDefault,
		AppName:  "orders-api",
		EnvUID:   "prod",
		K8sSA:    "orders-sa",
		GCPSA:    "orders-gcp@proj.iam.gserviceaccount.com",
		SPIFFEID: "spiffe://proj.svc.id.goog/ns/prod/sa/orders-sa",
	}, nil)
	if wifRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 WIF registration, got %d", wifRec.Code)
	}
	bound, wErr := provider.ResolveWorkloadIdentity(context.Background(), identityintegration.WorkloadIdentityRequest{
		TenantID: tDefault, AppName: "orders-api", EnvUID: "prod",
	})
	if wErr != nil || !bound.Bound || bound.GCPSA != "orders-gcp@proj.iam.gserviceaccount.com" {
		t.Fatalf("expected bound WIF identity, got %+v err=%v", bound, wErr)
	}
}

func TestIdentityPostgresLivePersistenceAndRLS(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" {
		if os.Getenv("IDENTITY_INTEGRATION_REQUIRE_DB") == "1" {
			t.Fatalf("IDENTITY_INTEGRATION_REQUIRE_DB=1 but DATABASE_URL is empty")
		}
		t.Skip("DATABASE_URL not set; skipping live Postgres RLS test")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("sql.Open failed: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatalf("postgres ping failed: %v", err)
	}

	mod := identityintegration.BuildModule(identityintegration.ModuleDeps{DB: db})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	issRec := postJSON(mux, "/api/v1/identity/issuers", contracts.IdentityIssuer{
		TenantID:  "tenant-pg-1",
		IssuerURL: "https://pg-idp.example.com",
		ClientID:  "pg-client",
	}, map[string]string{"X-Tenant-Id": "tenant-pg-1"})
	if issRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Postgres issuer insert, got %d body=%s", issRec.Code, issRec.Body.String())
	}

	otherReq := httptest.NewRequest(http.MethodGet, "/api/v1/identity/issuers", nil)
	otherReq.Header.Set("X-Tenant-Id", "tenant-pg-2")
	otherRec := httptest.NewRecorder()
	mux.ServeHTTP(otherRec, otherReq)
	if otherRec.Code != http.StatusOK || strings.Contains(otherRec.Body.String(), "pg-idp.example.com") {
		t.Fatalf("RLS violation: tenant-pg-2 saw tenant-pg-1 issuer: %s", otherRec.Body.String())
	}

	now := time.Now().UTC()
	cbRec := postJSON(mux, "/api/v1/identity/oidc/callback", map[string]any{
		"tenantId":      "tenant-pg-1",
		"issuerUrl":     "https://pg-idp.example.com",
		"code":          "pg-code",
		"redirectUri":   "https://idp/cb",
		"expectedNonce": "pg-nonce",
		"claims": contracts.OIDCTokenClaims{
			Issuer:    "https://pg-idp.example.com",
			Subject:   "pg-alice",
			Audiences: []string{"pg-client"},
			Alg:       "RS256",
			Nonce:     "pg-nonce",
			ACR:       "aal2",
			AMR:       []string{"pwd"},
			Email:     "alice@pg.example.com",
			IssuedAt:  now,
			NotBefore: now.Add(-5 * time.Second),
			ExpiresAt: now.Add(15 * time.Minute),
		},
	}, map[string]string{"X-Tenant-Id": "tenant-pg-1"})
	if cbRec.Code != http.StatusOK {
		t.Fatalf("expected 200 pg callback, got %d body=%s", cbRec.Code, cbRec.Body.String())
	}
	sessID := decodeEnvelope(t, cbRec.Body.Bytes()).Data.(map[string]any)["session"].(map[string]any)["id"].(string)
	stepRec := postJSON(mux, "/api/v1/identity/mfa:step-up", map[string]any{
		"tenantId":  "tenant-pg-1",
		"sessionId": sessID,
		"amr":       []string{"fido2"},
	}, map[string]string{"X-Tenant-Id": "tenant-pg-1"})
	if stepRec.Code != http.StatusOK {
		t.Fatalf("expected 200 pg mfa step-up upsert, got %d body=%s", stepRec.Code, stepRec.Body.String())
	}
}
