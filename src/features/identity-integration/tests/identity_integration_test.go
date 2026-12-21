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
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"math/big"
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
	sharedErrors "internal-developer-platform/src/shared/errors"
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

func newTestSignalJWKS(t *testing.T, kid string) (*rsa.PrivateKey, *httptest.Server) {
	t.Helper()
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa keygen failed: %v", err)
	}
	nEnc := base64.RawURLEncoding.EncodeToString(privKey.N.Bytes())
	eEnc := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(privKey.E)).Bytes())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{
				{"kty": "RSA", "kid": kid, "n": nEnc, "e": eEnc},
			},
		})
	}))
	t.Cleanup(srv.Close)
	return privKey, srv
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

func TestIdentityRESTAPIClosedSchemaEnvelopeETagAndFlows(t *testing.T) {
	tAlpha := uniqueIdentityTenant("tenant-alpha")
	signalKey, signalJWKS := newTestSignalJWKS(t, "sig-kid-1")
	mod := identityintegration.BuildModule(identityintegration.ModuleDeps{
		DB: openIdentityTestDB(t),
		Config: &config.AppConfig{
			Identity: config.IdentityConfig{
				UserTokenTTLSeconds: 900,
				CITokenTTLSeconds:   3600,
				SessionMaxSeconds:   28800,
				StepUpMaxAgeSeconds: 300,
				ClockSkewSeconds:    60,
				ReconMinRatio:       0.85,
			},
		},
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	badRec := postJSON(mux, "/api/v1/identity/issuers", map[string]any{
		"tenantId":      tAlpha,
		"issuerUrl":     "https://idp.example.com",
		"clientId":      "idp-client",
		"unknownFieldX": true,
	}, nil)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 DisallowUnknownFields rejection, got %d body=%s", badRec.Code, badRec.Body.String())
	}
	var prob sharedErrors.ProblemDetails
	if err := json.Unmarshal(badRec.Body.Bytes(), &prob); err != nil {
		t.Fatalf("failed to decode ProblemDetails: %v body=%s", err, badRec.Body.String())
	}
	if prob.Status != http.StatusBadRequest || prob.Code == "" || prob.RequestID == "" {
		t.Fatalf("expected RFC 9457 ProblemDetails with status/code/requestId, got %+v", prob)
	}

	issRec := postJSON(mux, "/api/v1/identity/issuers", contracts.IdentityIssuer{
		TenantID:  tAlpha,
		IssuerURL: "https://idp.example.com",
		ClientID:  "idp-client",
		JWKSURI:   signalJWKS.URL,
	}, map[string]string{"X-Tenant-Id": tAlpha, "X-Correlation-Id": "corr-1"})
	if issRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 issuer registration, got %d body=%s", issRec.Code, issRec.Body.String())
	}
	_ = decodeEnvelope(t, issRec.Body.Bytes())

	authReq := httptest.NewRequest(http.MethodGet, "/api/v1/identity/oidc/authorize?tenantId="+tAlpha+"&issuer_url=https://idp.example.com&redirect_uri=https://idp/cb", nil)
	authRec := httptest.NewRecorder()
	mux.ServeHTTP(authRec, authReq)
	if authRec.Code != http.StatusOK {
		t.Fatalf("expected 200 authorize payload, got %d", authRec.Code)
	}
	authEnv := decodeEnvelope(t, authRec.Body.Bytes())
	authMap := authEnv.Data.(map[string]any)
	if authMap["codeChallengeMethod"] != "S256" || authMap["codeChallenge"] == "" {
		t.Fatalf("expected PKCE S256 challenge, got %+v", authMap)
	}

	now := time.Now().UTC()
	cbRec := postJSON(mux, "/api/v1/identity/oidc/callback", map[string]any{
		"tenantId":      tAlpha,
		"issuerUrl":     "https://idp.example.com",
		"code":          "code-1",
		"redirectUri":   "https://idp/cb",
		"pkceVerifier":  "verifier",
		"expectedNonce": "nonce-1",
		"claims": contracts.OIDCTokenClaims{
			Issuer:    "https://idp.example.com",
			Subject:   "alice-sub",
			Audiences: []string{"idp-client"},
			Alg:       "RS256",
			Nonce:     "nonce-1",
			ACR:       "aal2",
			AMR:       []string{"pwd"},
			Email:     "alice@example.com",
			Groups:    []string{"grp-devs"},
			IssuedAt:  now,
			NotBefore: now.Add(-5 * time.Second),
			ExpiresAt: now.Add(15 * time.Minute),
		},
	}, map[string]string{"X-Tenant-Id": tAlpha})
	if cbRec.Code != http.StatusOK {
		t.Fatalf("expected 200 oidc callback, got %d body=%s", cbRec.Code, cbRec.Body.String())
	}
	cbEnv := decodeEnvelope(t, cbRec.Body.Bytes())
	cbData := cbEnv.Data.(map[string]any)
	userObj := cbData["user"].(map[string]any)
	sessObj := cbData["session"].(map[string]any)
	userID := userObj["id"].(string)
	sessID := sessObj["id"].(string)
	if userObj["status"] != string(contracts.UserStatusPendingApproval) {
		t.Fatalf("expected JIT user PENDING_APPROVAL until approved, got %v", userObj["status"])
	}

	patchNoMatch := httptest.NewRequest(http.MethodPatch, "/api/v1/identity/users/"+userID, strings.NewReader(`{"status":"ACTIVE"}`))
	patchNoMatch.Header.Set("X-Tenant-Id", tAlpha)
	patchNoMatch.Header.Set("If-Match", `"999"`)
	patchRec := httptest.NewRecorder()
	mux.ServeHTTP(patchRec, patchNoMatch)
	if patchRec.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 Precondition Failed on stale ETag, got %d body=%s", patchRec.Code, patchRec.Body.String())
	}

	appRec := postJSON(mux, "/api/v1/identity/users:approve", map[string]any{
		"tenantId": tAlpha,
		"userId":   userID,
		"approver": "sec-lead",
	}, map[string]string{"X-Tenant-Id": tAlpha})
	if appRec.Code != http.StatusOK {
		t.Fatalf("expected 200 approve user, got %d body=%s", appRec.Code, appRec.Body.String())
	}

	stepBad := postJSON(mux, "/api/v1/identity/mfa:step-up", map[string]any{
		"tenantId":  tAlpha,
		"sessionId": sessID,
		"amr":       []string{"otp"},
	}, map[string]string{"X-Tenant-Id": tAlpha})
	if stepBad.Code != http.StatusForbidden {
		t.Fatalf("expected 403 rejecting non-phishing-resistant MFA factor, got %d", stepBad.Code)
	}

	stepOK := postJSON(mux, "/api/v1/identity/mfa:step-up", map[string]any{
		"tenantId":  tAlpha,
		"sessionId": sessID,
		"amr":       []string{"fido2"},
	}, map[string]string{"X-Tenant-Id": tAlpha})
	if stepOK.Code != http.StatusOK {
		t.Fatalf("expected 200 step-up with fido2, got %d body=%s", stepOK.Code, stepOK.Body.String())
	}

	tokBad := postJSON(mux, "/api/v1/identity/tokens:exchange", map[string]any{
		"tenantId":       tAlpha,
		"agentId":        "deploy-agent",
		"targetAudience": "k8s",
	}, map[string]string{"X-Tenant-Id": tAlpha})
	if tokBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when agent token exchange omits delegatingSubject, got %d", tokBad.Code)
	}

	bgBad := postJSON(mux, "/api/v1/identity/break-glass:activate", map[string]any{
		"tenantId":  tAlpha,
		"holderOne": "op-a",
		"holderTwo": "op-a",
		"reason":    "outage",
	}, map[string]string{"X-Tenant-Id": tAlpha})
	if bgBad.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when break-glass holders are identical, got %d", bgBad.Code)
	}
	bgOK := postJSON(mux, "/api/v1/identity/break-glass:activate", map[string]any{
		"tenantId":  tAlpha,
		"holderOne": "op-a",
		"holderTwo": "op-b",
		"reason":    "sev0 outage",
	}, map[string]string{"X-Tenant-Id": tAlpha})
	if bgOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid dual-custody breakglass, got %d", bgOK.Code)
	}

	unsignedLogout := postJSON(mux, "/api/v1/identity/oidc/backchannel-logout", contracts.SignalEvent{
		Issuer:    "https://idp.example.com",
		Audience:  "idp-client",
		Alg:       "RS256",
		SessionID: sessID,
		EventType: "session-revoked",
		IssuedAt:  time.Now().UTC(),
	}, map[string]string{"X-Tenant-Id": tAlpha})
	if unsignedLogout.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 rejecting unsigned backchannel logout payload, got %d body=%s", unsignedLogout.Code, unsignedLogout.Body.String())
	}

	missingIATToken := signSignalJWT(t, signalKey, "sig-kid-1", jwt.MapClaims{
		"iss":       "https://idp.example.com",
		"aud":       "idp-client",
		"sid":       sessID,
		"eventType": "session-revoked",
	})
	missingIATRec := postJSON(mux, "/api/v1/identity/oidc/backchannel-logout", map[string]any{
		"logout_token": missingIATToken,
	}, map[string]string{"X-Tenant-Id": tAlpha})
	if missingIATRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting backchannel logout token missing iat, got %d body=%s", missingIATRec.Code, missingIATRec.Body.String())
	}

	signedLogout := signSignalJWT(t, signalKey, "sig-kid-1", jwt.MapClaims{
		"iss":       "https://idp.example.com",
		"aud":       "idp-client",
		"sid":       sessID,
		"eventType": "session-revoked",
		"iat":       time.Now().UTC().Unix(),
	})
	logoutRec := postJSON(mux, "/api/v1/identity/oidc/backchannel-logout", map[string]any{
		"logout_token": signedLogout,
	}, map[string]string{"X-Tenant-Id": tAlpha})
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("expected 200 backchannel logout signal, got %d body=%s", logoutRec.Code, logoutRec.Body.String())
	}

	sessGetReq := httptest.NewRequest(http.MethodGet, "/api/v1/identity/sessions/"+sessID, nil)
	sessGetReq.Header.Set("X-Tenant-Id", tAlpha)
	sessGetRec := httptest.NewRecorder()
	mux.ServeHTTP(sessGetRec, sessGetReq)
	sessEnv := decodeEnvelope(t, sessGetRec.Body.Bytes())
	if sessEnv.Data.(map[string]any)["revokedAt"] == nil {
		t.Fatalf("expected session revoked after backchannel logout signal")
	}

	auditReq := httptest.NewRequest(http.MethodGet, "/api/v1/identity/audit-logs", nil)
	auditReq.Header.Set("X-Tenant-Id", tAlpha)
	auditRec := httptest.NewRecorder()
	mux.ServeHTTP(auditRec, auditReq)
	if auditRec.Code != http.StatusOK || !strings.Contains(auditRec.Body.String(), "breakglass.activated") {
		t.Fatalf("expected break-glass event in audit logs, got %d body=%s", auditRec.Code, auditRec.Body.String())
	}
}

func TestIdentitySCIMReconcileMappingsSessionRefreshAndSSF(t *testing.T) {
	tScim := uniqueIdentityTenant("t-scim")
	mod := identityintegration.BuildModule(identityintegration.ModuleDeps{
		DB: openIdentityTestDB(t),
		Config: &config.AppConfig{
			Identity: config.IdentityConfig{
				UserTokenTTLSeconds: 900,
				CITokenTTLSeconds:   3600,
				SessionMaxSeconds:   28800,
				StepUpMaxAgeSeconds: 300,
				ClockSkewSeconds:    60,
				ReconMinRatio:       0.85,
			},
		},
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	scimCreate := postJSON(mux, "/api/v1/identity/scim/v2/Users", contracts.IdentityUser{
		TenantID:    tScim,
		Issuer:      "https://idp.example.com",
		Subject:     "bob-sub",
		Email:       "bob@example.com",
		DisplayName: "Bob",
		Groups:      []string{"grp-sre"},
	}, map[string]string{"X-Tenant-Id": tScim})
	if scimCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 SCIM user create, got %d body=%s", scimCreate.Code, scimCreate.Body.String())
	}
	scimID := decodeEnvelope(t, scimCreate.Body.Bytes()).Data.(map[string]any)["id"].(string)

	scimGet := httptest.NewRecorder()
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/identity/scim/v2/Users/"+scimID, nil)
	reqGet.Header.Set("X-Tenant-Id", tScim)
	mux.ServeHTTP(scimGet, reqGet)
	if scimGet.Code != http.StatusOK || !strings.Contains(scimGet.Body.String(), "bob@example.com") {
		t.Fatalf("expected 200 SCIM user get, got %d body=%s", scimGet.Code, scimGet.Body.String())
	}

	grpCreate := postJSON(mux, "/api/v1/identity/scim/v2/Groups", map[string]any{
		"tenantId":    tScim,
		"groupId":     "grp-sre",
		"displayName": "SRE Team",
	}, map[string]string{"X-Tenant-Id": tScim})
	if grpCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 SCIM group sync, got %d body=%s", grpCreate.Code, grpCreate.Body.String())
	}

	mapCreate := postJSON(mux, "/api/v1/identity/group-mappings", contracts.GroupRoleMapping{
		TenantID: tScim,
		GroupID:  "grp-sre",
		RoleName: "platform-viewer",
		Scope:    "staging",
	}, map[string]string{"X-Tenant-Id": tScim})
	if mapCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 group-mapping create, got %d body=%s", mapCreate.Code, mapCreate.Body.String())
	}
	mapID := decodeEnvelope(t, mapCreate.Body.Bytes()).Data.(map[string]any)["id"].(string)

	mapApprove := postJSON(mux, "/api/v1/identity/group-mappings:approve", map[string]any{
		"tenantId": tScim,
		"id":       mapID,
		"approver": "sec-lead",
	}, map[string]string{"X-Tenant-Id": tScim})
	if mapApprove.Code != http.StatusOK {
		t.Fatalf("expected 200 group-mapping approve, got %d body=%s", mapApprove.Code, mapApprove.Body.String())
	}

	mapDelReq := httptest.NewRequest(http.MethodDelete, "/api/v1/identity/group-mappings/"+mapID, nil)
	mapDelReq.Header.Set("X-Tenant-Id", tScim)
	mapDelRec := httptest.NewRecorder()
	mux.ServeHTTP(mapDelRec, mapDelReq)
	if mapDelRec.Code != http.StatusOK {
		t.Fatalf("expected 200 group-mapping delete, got %d body=%s", mapDelRec.Code, mapDelRec.Body.String())
	}

	reconBad := postJSON(mux, "/api/v1/identity/reconcile:trigger", map[string]any{
		"tenantId": tScim,
		"roster": map[string]any{
			"activeUsers": []any{},
			"lastCount":   100,
		},
	}, map[string]string{"X-Tenant-Id": tScim})
	if reconBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 ID-09 partial-roster abort, got %d body=%s", reconBad.Code, reconBad.Body.String())
	}

	reconOK := postJSON(mux, "/api/v1/identity/reconcile:trigger", map[string]any{
		"tenantId": tScim,
		"roster": map[string]any{
			"activeUsers": []contracts.IdentityUser{
				{Issuer: "https://idp.example.com", Subject: "bob-sub"},
			},
			"lastCount": 1,
		},
	}, map[string]string{"X-Tenant-Id": tScim})
	if reconOK.Code != http.StatusOK {
		t.Fatalf("expected 200 reconcile trigger, got %d body=%s", reconOK.Code, reconOK.Body.String())
	}

	scimSigKey, scimSigJWKS := newTestSignalJWKS(t, "scim-sig-kid-1")
	issRec := postJSON(mux, "/api/v1/identity/issuers", contracts.IdentityIssuer{
		TenantID: tScim, IssuerURL: "https://idp.example.com", ClientID: "c1", JWKSURI: scimSigJWKS.URL,
	}, map[string]string{"X-Tenant-Id": tScim})
	if issRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 issuer, got %d", issRec.Code)
	}
	now := time.Now().UTC()
	cbRec := postJSON(mux, "/api/v1/identity/oidc/callback", map[string]any{
		"tenantId": tScim, "issuerUrl": "https://idp.example.com", "code": "c",
		"redirectUri": "https://idp/cb", "expectedNonce": "n1",
		"claims": contracts.OIDCTokenClaims{
			Issuer: "https://idp.example.com", Subject: "bob-sub", Audiences: []string{"c1"},
			Alg: "RS256", Nonce: "n1", IssuedAt: now, NotBefore: now.Add(-time.Second), ExpiresAt: now.Add(15 * time.Minute),
		},
	}, map[string]string{"X-Tenant-Id": tScim})
	if cbRec.Code != http.StatusOK {
		t.Fatalf("expected 200 callback, got %d", cbRec.Code)
	}
	sessID := decodeEnvelope(t, cbRec.Body.Bytes()).Data.(map[string]any)["session"].(map[string]any)["id"].(string)

	refRec := postJSON(mux, "/api/v1/identity/sessions:refresh", map[string]any{
		"tenantId": tScim, "sessionId": sessID,
	}, map[string]string{"X-Tenant-Id": tScim})
	if refRec.Code != http.StatusOK {
		t.Fatalf("expected 200 session refresh, got %d body=%s", refRec.Code, refRec.Body.String())
	}

	signedSSF := signSignalJWT(t, scimSigKey, "scim-sig-kid-1", jwt.MapClaims{
		"iss": "https://idp.example.com", "aud": "c1", "sid": sessID,
		"eventType": "caep-session-revoked", "iat": time.Now().UTC().Unix(),
	})
	ssfRec := postJSON(mux, "/api/v1/identity/ssf/events", map[string]any{
		"token": signedSSF,
	}, map[string]string{"X-Tenant-Id": tScim})
	if ssfRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 SSF event accepted, got %d body=%s", ssfRec.Code, ssfRec.Body.String())
	}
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

func TestIdentityJWKSPreSessionRevocationDelegationCookiesAndTerraform(t *testing.T) {
	tSec := uniqueIdentityTenant("t-sec")
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa keygen failed: %v", err)
	}
	nEnc := base64.RawURLEncoding.EncodeToString(privKey.N.Bytes())
	eEnc := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(privKey.E)).Bytes())
	jwksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{
				{"kty": "RSA", "kid": "kid-1", "n": nEnc, "e": eEnc},
			},
		})
	}))
	defer jwksSrv.Close()

	gitHostSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "org/orders-repo") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":998877}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer gitHostSrv.Close()

	mod := identityintegration.BuildModule(identityintegration.ModuleDeps{
		DB:             openIdentityTestDB(t),
		GitHostBaseURL: gitHostSrv.URL,
		Config: &config.AppConfig{
			Identity: config.IdentityConfig{
				JWKSMinRefreshSeconds: 60,
				IdentityProjectID:     "idp-identity-prod",
				StepUpMaxAgeSeconds:   300,
			},
		},
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	issRec := postJSON(mux, "/api/v1/identity/issuers", contracts.IdentityIssuer{
		TenantID:  tSec,
		IssuerURL: "https://jwks-idp.example.com",
		ClientID:  "sec-client",
		JWKSURI:   jwksSrv.URL,
	}, map[string]string{"X-Tenant-Id": tSec})
	if issRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 issuer create, got %d body=%s", issRec.Code, issRec.Body.String())
	}

	authReq := httptest.NewRequest(http.MethodGet, "/api/v1/identity/oidc/authorize?tenantId="+tSec+"&issuer_url=https://jwks-idp.example.com&redirect_uri=https://idp/cb", nil)
	authRec := httptest.NewRecorder()
	mux.ServeHTTP(authRec, authReq)
	if authRec.Code != http.StatusOK {
		t.Fatalf("expected 200 authorize, got %d", authRec.Code)
	}
	authEnv := decodeEnvelope(t, authRec.Body.Bytes())
	authData := authEnv.Data.(map[string]any)
	state := authData["state"].(string)
	nonce := authData["nonce"].(string)
	var stateCookie *http.Cookie
	for _, ck := range authRec.Result().Cookies() {
		if ck.Name == "idp_oidc_state" {
			stateCookie = ck
		}
	}
	if stateCookie == nil || !stateCookie.HttpOnly || !stateCookie.Secure || stateCookie.Value != state {
		t.Fatalf("expected HttpOnly Secure idp_oidc_state cookie matching state, got %+v", stateCookie)
	}

	now := time.Now().UTC()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":   "https://jwks-idp.example.com",
		"sub":   "carol-sub",
		"aud":   "sec-client",
		"nonce": nonce,
		"acr":   "aal2",
		"amr":   []string{"fido2"},
		"email": "carol@example.com",
		"iat":   now.Unix(),
		"nbf":   now.Add(-5 * time.Second).Unix(),
		"exp":   now.Add(15 * time.Minute).Unix(),
	})
	tok.Header["kid"] = "kid-1"
	rawSigned, err := tok.SignedString(privKey)
	if err != nil {
		t.Fatalf("sign JWT failed: %v", err)
	}

	b, _ := json.Marshal(map[string]any{
		"tenantId":    tSec,
		"issuerUrl":   "https://jwks-idp.example.com",
		"redirectUri": "https://idp/cb",
		"state":       state,
		"rawIdToken":  rawSigned,
	})
	cbReq := httptest.NewRequest(http.MethodPost, "/api/v1/identity/oidc/callback", bytes.NewReader(b))
	cbReq.Header.Set("X-Tenant-Id", tSec)
	cbReq.AddCookie(stateCookie)
	cbRec := httptest.NewRecorder()
	mux.ServeHTTP(cbRec, cbReq)
	if cbRec.Code != http.StatusOK {
		t.Fatalf("expected 200 signed JWKS callback, got %d body=%s", cbRec.Code, cbRec.Body.String())
	}
	var sessCookie *http.Cookie
	for _, ck := range cbRec.Result().Cookies() {
		if ck.Name == "idp_session_id" {
			sessCookie = ck
		}
	}
	if sessCookie == nil || !sessCookie.HttpOnly || !sessCookie.Secure {
		t.Fatalf("expected HttpOnly Secure idp_session_id cookie, got %+v", sessCookie)
	}

	replayReq := httptest.NewRequest(http.MethodPost, "/api/v1/identity/oidc/callback", bytes.NewReader(b))
	replayReq.Header.Set("X-Tenant-Id", tSec)
	replayReq.AddCookie(stateCookie)
	replayRec := httptest.NewRecorder()
	mux.ServeHTTP(replayRec, replayReq)
	if replayRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on replayed PKCE state, got %d body=%s", replayRec.Code, replayRec.Body.String())
	}

	badKidTok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": "https://jwks-idp.example.com", "sub": "carol-sub", "aud": "sec-client",
		"exp": now.Add(15 * time.Minute).Unix(),
	})
	badKidTok.Header["kid"] = "unknown-kid"
	badSigned, _ := badKidTok.SignedString(privKey)
	badKidRec := postJSON(mux, "/api/v1/identity/oidc/callback", map[string]any{
		"tenantId":   tSec,
		"issuerUrl":  "https://jwks-idp.example.com",
		"rawIdToken": badSigned,
	}, map[string]string{"X-Tenant-Id": tSec})
	if badKidRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 rate-limited unknown kid rejection, got %d body=%s", badKidRec.Code, badKidRec.Body.String())
	}

	signedPreLogout := signSignalJWT(t, privKey, "kid-1", jwt.MapClaims{
		"iss":       "https://jwks-idp.example.com",
		"aud":       "sec-client",
		"sub":       "dave-pre-logout",
		"eventType": "session-revoked",
		"iat":       now.Add(10 * time.Second).Unix(),
	})
	preLogout := postJSON(mux, "/api/v1/identity/oidc/backchannel-logout", map[string]any{
		"logout_token": signedPreLogout,
	}, map[string]string{"X-Tenant-Id": tSec})
	if preLogout.Code != http.StatusOK {
		t.Fatalf("expected 200 pre-session logout marker, got %d body=%s", preLogout.Code, preLogout.Body.String())
	}
	daveCB := postJSON(mux, "/api/v1/identity/oidc/callback", map[string]any{
		"tenantId": tSec, "issuerUrl": "https://jwks-idp.example.com", "expectedNonce": "n-d",
		"claims": contracts.OIDCTokenClaims{
			Issuer: "https://jwks-idp.example.com", Subject: "dave-pre-logout", Audiences: []string{"sec-client"},
			Alg: "RS256", Nonce: "n-d", IssuedAt: now, NotBefore: now.Add(-time.Second), ExpiresAt: now.Add(15 * time.Minute),
		},
	}, map[string]string{"X-Tenant-Id": tSec})
	if daveCB.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 EC-I13 pre-session revocation marker block, got %d body=%s", daveCB.Code, daveCB.Body.String())
	}

	scimUsr := postJSON(mux, "/api/v1/identity/scim/v2/Users", contracts.IdentityUser{
		TenantID: tSec, Issuer: "https://jwks-idp.example.com", Subject: "active-delegator", Status: contracts.UserStatusActive,
	}, map[string]string{"X-Tenant-Id": tSec})
	if scimUsr.Code != http.StatusCreated {
		t.Fatalf("expected 201 scim user, got %d", scimUsr.Code)
	}
	usrID := decodeEnvelope(t, scimUsr.Body.Bytes()).Data.(map[string]any)["id"].(string)

	agentOK := postJSON(mux, "/api/v1/identity/tokens:exchange", map[string]any{
		"tenantId": tSec, "agentId": "ops-agent", "delegatingSubject": "active-delegator", "targetAudience": "k8s",
	}, map[string]string{"X-Tenant-Id": tSec})
	if agentOK.Code != http.StatusOK {
		t.Fatalf("expected 200 agent delegation for active user, got %d body=%s", agentOK.Code, agentOK.Body.String())
	}
	delRec := httptest.NewRecorder()
	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/identity/users/"+usrID, nil)
	delReq.Header.Set("X-Tenant-Id", tSec)
	mux.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("expected 200 suspend delegator, got %d", delRec.Code)
	}
	agentBlocked := postJSON(mux, "/api/v1/identity/tokens:exchange", map[string]any{
		"tenantId": tSec, "agentId": "ops-agent", "delegatingSubject": "active-delegator", "targetAudience": "k8s",
	}, map[string]string{"X-Tenant-Id": tSec})
	if agentBlocked.Code != http.StatusForbidden {
		t.Fatalf("expected 403 EC-I15 block after delegator suspended, got %d body=%s", agentBlocked.Code, agentBlocked.Body.String())
	}

	ciRec := postJSON(mux, "/api/v1/identity/ci-trust", contracts.CITrustPolicy{
		TenantID:         tSec,
		ServiceName:      "orders",
		Environment:      "prod",
		RepositoryID:     "org/orders-repo",
		OwnerIDCondition: "github.repository_owner_id == '42'",
		ProtectedRefs:    []string{"refs/heads/main"},
	}, map[string]string{"X-Tenant-Id": tSec})
	if ciRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 ci-trust create, got %d body=%s", ciRec.Code, ciRec.Body.String())
	}
	ciData := decodeEnvelope(t, ciRec.Body.Bytes()).Data.(map[string]any)
	ciID := ciData["id"].(string)
	if ciData["resolvedRepoId"] != "998877" || !strings.Contains(ciData["terraformStackHcl"].(string), "attribute.repository_id/998877") {
		t.Fatalf("expected resolved repo id 998877 and Terraform HCL, got %+v", ciData)
	}
	appRec := postJSON(mux, "/api/v1/identity/ci-trust/"+ciID+":approve", map[string]any{"approver": "sec-lead"}, map[string]string{"X-Tenant-Id": tSec})
	if appRec.Code != http.StatusOK {
		t.Fatalf("expected 200 ci-trust approve, got %d", appRec.Code)
	}
	appData := decodeEnvelope(t, appRec.Body.Bytes()).Data.(map[string]any)
	if !strings.HasPrefix(appData["prRef"].(string), "pr/ci-trust-") {
		t.Fatalf("expected PR ref on approve, got %+v", appData)
	}

	failCI := postJSON(mux, "/api/v1/identity/ci-trust", contracts.CITrustPolicy{
		TenantID:         tSec,
		ServiceName:      "orders",
		Environment:      "prod",
		RepositoryID:     "org/missing-repo",
		OwnerIDCondition: "github.repository_owner_id == '42'",
	}, map[string]string{"X-Tenant-Id": tSec})
	if failCI.Code < 400 {
		t.Fatalf("expected fail-closed error when Git host cannot resolve slug, got %d body=%s", failCI.Code, failCI.Body.String())
	}

	provPost := postJSON(mux, "/api/v1/identity/providers", contracts.IdentityIssuer{
		TenantID: tSec, IssuerURL: "https://prov-idp.example.com", ClientID: "prov-c",
	}, map[string]string{"X-Tenant-Id": tSec})
	if provPost.Code != http.StatusCreated {
		t.Fatalf("expected 201 POST /api/v1/identity/providers, got %d body=%s", provPost.Code, provPost.Body.String())
	}

	auth2Req := httptest.NewRequest(http.MethodGet, "/api/v1/identity/oidc/authorize?tenantId="+tSec+"&issuer_url=https://prov-idp.example.com&redirect_uri=https://idp/cb", nil)
	auth2Rec := httptest.NewRecorder()
	mux.ServeHTTP(auth2Rec, auth2Req)
	st2 := decodeEnvelope(t, auth2Rec.Body.Bytes()).Data.(map[string]any)["state"].(string)
	n2 := decodeEnvelope(t, auth2Rec.Body.Bytes()).Data.(map[string]any)["nonce"].(string)
	var st2Cookie *http.Cookie
	for _, ck := range auth2Rec.Result().Cookies() {
		if ck.Name == "idp_oidc_state" {
			st2Cookie = ck
		}
	}
	getCBReq := httptest.NewRequest(http.MethodGet, "/api/v1/identity/oidc/callback?tenantId="+tSec+"&issuer_url=https://prov-idp.example.com&redirect_uri=https://idp/cb&state="+st2+"&nonce="+n2, nil)
	_ = getCBReq
	tok2 := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": "https://jwks-idp.example.com", "sub": "get-cb-user", "aud": "sec-client",
		"nonce": nonce, "iat": now.Unix(), "nbf": now.Add(-time.Second).Unix(), "exp": now.Add(15 * time.Minute).Unix(),
	})
	tok2.Header["kid"] = "kid-1"
	raw2, _ := tok2.SignedString(privKey)
	auth3Req := httptest.NewRequest(http.MethodGet, "/api/v1/identity/oidc/authorize?tenantId="+tSec+"&issuer_url=https://jwks-idp.example.com&redirect_uri=https://idp/cb", nil)
	auth3Rec := httptest.NewRecorder()
	mux.ServeHTTP(auth3Rec, auth3Req)
	st3 := decodeEnvelope(t, auth3Rec.Body.Bytes()).Data.(map[string]any)["state"].(string)
	n3 := decodeEnvelope(t, auth3Rec.Body.Bytes()).Data.(map[string]any)["nonce"].(string)
	tok3 := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": "https://jwks-idp.example.com", "sub": "get-cb-user", "aud": "sec-client",
		"nonce": n3, "iat": now.Unix(), "nbf": now.Add(-time.Second).Unix(), "exp": now.Add(15 * time.Minute).Unix(),
	})
	tok3.Header["kid"] = "kid-1"
	raw3, _ := tok3.SignedString(privKey)
	_ = raw2
	_ = st2Cookie
	getCB := httptest.NewRequest(http.MethodGet, "/api/v1/identity/oidc/callback?tenantId="+tSec+"&issuer_url=https://jwks-idp.example.com&redirect_uri=https://idp/cb&state="+st3+"&id_token="+raw3, nil)
	getCBRec := httptest.NewRecorder()
	mux.ServeHTTP(getCBRec, getCB)
	if getCBRec.Code != http.StatusOK {
		t.Fatalf("expected 200 GET /api/v1/identity/oidc/callback, got %d body=%s", getCBRec.Code, getCBRec.Body.String())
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
