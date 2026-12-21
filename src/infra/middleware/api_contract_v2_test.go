/*
ALGORITHM & ARCHITECTURE BLUEPRINT: API CONTRACT V2.0 PART IX VERIFICATION SUITE

1. Purpose:
  - Verifies outer HTTP contract chain precedence (504 > 431 > 429 > 406 > 400), panic redaction (500),
    CORS headers, strict JSON bounds (body/depth/array), all-4-header principal matching (403 TENANT_MISMATCH),
    fenced storage-backed idempotency (400/409/422/202 pending_confirmation), HMAC signed cursor pagination
    (400 CURSOR_INVALID / limit bounds), ProblemDetails fields, Cache-Control: no-store, and 405 Allow headers.

2. Invariants:
  - Restores default API config on test cleanup so suite execution stays order-independent.
  - Zero inline comments inside function bodies (C-01).
*/
package middleware

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
	"internal-developer-platform/src/shared/types"
)

type stubAuthz struct {
	subject *authz.SubjectContext
	err     error
}

func (s *stubAuthz) Check(_ context.Context, _ authz.CheckRequest) (authz.Decision, *kernel.PortError) {
	return authz.DecisionPermit, nil
}

func (s *stubAuthz) AuthenticateAndAuthorizeHTTP(_ context.Context, _ string, _ authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	return s.subject, s.err
}

func (s *stubAuthz) VerifyImpersonation(_ context.Context, _ bool, _ bool, _ bool) error {
	return nil
}

func (s *stubAuthz) VerifyDelegationScope(_ context.Context, _ bool, _, _ string) error {
	return nil
}

func asTenant(r *http.Request, tenant string) *http.Request {
	r.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+"token")
	return r.WithContext(context.WithValue(r.Context(), SubjectContextKey, &authz.SubjectContext{ID: "u1", TenantID: tenant}))
}

func TestContractChain_Precedence_And_Safety(t *testing.T) {
	t.Cleanup(func() { ConfigureAPIContract(config.DefaultAPIConfig()) })

	cfg := config.DefaultAPIConfig()
	cfg.Limits.MaxHeaderBytes = 256
	cfg.RateLimit.PreAuthRPS = 1
	cfg.RateLimit.PreAuthBurst = 2
	cfg.CORS.AllowedOrigins = []string{"https://console.example.gov"}

	deadlineHandler := ContractChain(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		WriteSuccessEnvelope(w, r, http.StatusOK, map[string]string{"ok": "late"})
	}))

	dlCtx, dlCancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer dlCancel()
	dlReq := httptest.NewRequest(http.MethodGet, "/api/v1/deployments", nil).WithContext(dlCtx)
	dlRec := httptest.NewRecorder()
	deadlineHandler.ServeHTTP(dlRec, dlReq)
	if dlRec.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected 504 DEADLINE_EXCEEDED, got %d (%s)", dlRec.Code, dlRec.Body.String())
	}

	okHandler := ContractChain(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/panic" {
			panic("secret postgres dsn leaked")
		}
		WriteSuccessEnvelope(w, r, http.StatusOK, nil)
	}))

	bigHdrReq := httptest.NewRequest(http.MethodGet, "/api/v1/deployments", nil)
	bigHdrReq.Header.Set("X-Big", strings.Repeat("a", 400))
	bigHdrRec := httptest.NewRecorder()
	okHandler.ServeHTTP(bigHdrRec, bigHdrReq)
	if bigHdrRec.Code != http.StatusRequestHeaderFieldsTooLarge {
		t.Fatalf("expected 431 HEADERS_TOO_LARGE, got %d", bigHdrRec.Code)
	}

	corsReq := httptest.NewRequest(http.MethodOptions, "/api/v1/deployments", nil)
	corsReq.Header.Set("Origin", "https://console.example.gov")
	corsReq.Header.Set("Access-Control-Request-Method", http.MethodGet)
	corsRec := httptest.NewRecorder()
	okHandler.ServeHTTP(corsRec, corsReq)
	if corsRec.Code != http.StatusNoContent || corsRec.Header().Get("Access-Control-Allow-Origin") != "https://console.example.gov" {
		t.Fatalf("expected 204 CORS preflight for allowed origin, got %d hdr=%v", corsRec.Code, corsRec.Header())
	}

	rbac := NewRBACMiddleware(&stubAuthz{subject: &authz.SubjectContext{ID: "u1", TenantID: "t1"}})
	authed := ContractChain(cfg, rbac.RequirePermission(authz.ResourceInfrastructure, authz.ActionWrite, func(w http.ResponseWriter, r *http.Request) {
		WriteSuccessEnvelope(w, r, http.StatusOK, nil)
	}))

	badAcceptReq := httptest.NewRequest(http.MethodGet, "/api/v1/deployments", nil)
	badAcceptReq.RemoteAddr = "10.0.0.11:1234"
	badAcceptReq.Header.Set("Accept", "application/xml")
	badAcceptRec := httptest.NewRecorder()
	authed.ServeHTTP(badAcceptRec, asTenant(badAcceptReq, "t1"))
	if badAcceptRec.Code != http.StatusNotAcceptable {
		t.Fatalf("expected 406 NOT_ACCEPTABLE, got %d", badAcceptRec.Code)
	}

	badCTReq := httptest.NewRequest(http.MethodPost, "/api/v1/deployments", strings.NewReader("plain"))
	badCTReq.RemoteAddr = "10.0.0.15:1234"
	badCTReq.Header.Set("Content-Type", "text/plain")
	badCTRec := httptest.NewRecorder()
	authed.ServeHTTP(badCTRec, asTenant(badCTReq, "t1"))
	if badCTRec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 UNSUPPORTED_MEDIA_TYPE, got %d", badCTRec.Code)
	}

	badReqID := httptest.NewRequest(http.MethodGet, "/api/v1/deployments", nil)
	badReqID.RemoteAddr = "10.0.0.12:1234"
	badReqID.Header.Set("X-Request-Id", "bad id with spaces!!")
	badReqIDRec := httptest.NewRecorder()
	authed.ServeHTTP(badReqIDRec, asTenant(badReqID, "t1"))
	if badReqIDRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad X-Request-Id, got %d", badReqIDRec.Code)
	}

	badVerReq := httptest.NewRequest(http.MethodGet, "/api/v1/deployments", nil)
	badVerReq.RemoteAddr = "10.0.0.13:1234"
	badVerReq.Header.Set("X-Api-Version", "2.0")
	badVerRec := httptest.NewRecorder()
	authed.ServeHTTP(badVerRec, asTenant(badVerReq, "t1"))
	if badVerRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 VALIDATION_FAILED for mismatched X-Api-Version, got %d (%s)", badVerRec.Code, badVerRec.Body.String())
	}

	panicReq := httptest.NewRequest(http.MethodGet, "/panic", nil)
	panicReq.RemoteAddr = "10.0.0.14:1234"
	panicRec := httptest.NewRecorder()
	okHandler.ServeHTTP(panicRec, panicReq)
	if panicRec.Code != http.StatusInternalServerError || strings.Contains(panicRec.Body.String(), "secret postgres dsn") {
		t.Fatalf("expected redacted 500 response without panic leak, got %d body=%s", panicRec.Code, panicRec.Body.String())
	}

	for i := 0; i < 4; i++ {
		rlReq := httptest.NewRequest(http.MethodGet, "/api/v1/deployments", nil)
		rlReq.RemoteAddr = "10.0.0.99:5555"
		rlRec := httptest.NewRecorder()
		okHandler.ServeHTTP(rlRec, rlReq)
		if i >= 2 && rlRec.Code != http.StatusTooManyRequests {
			t.Fatalf("expected 429 pre-auth rate limit on request %d, got %d", i+1, rlRec.Code)
		}
		if rlRec.Code == http.StatusTooManyRequests && rlRec.Header().Get("Retry-After") == "" {
			t.Fatalf("expected Retry-After header on 429 response")
		}
	}

	for i := 0; i < 5; i++ {
		hzReq := httptest.NewRequest(http.MethodGet, constants.EndpointHealthz, nil)
		hzReq.RemoteAddr = "10.0.0.99:5555"
		hzRec := httptest.NewRecorder()
		okHandler.ServeHTTP(hzRec, hzReq)
		if hzRec.Code != http.StatusOK {
			t.Fatalf("expected health probe immune to rate limit, got %d", hzRec.Code)
		}
	}
}

func TestDecodeStrictJSON_PayloadAndStructuralLimits(t *testing.T) {
	t.Cleanup(func() { ConfigureAPIContract(config.DefaultAPIConfig()) })

	cfg := config.DefaultAPIConfig()
	cfg.Limits.MaxBodyBytes = 128
	ConfigureAPIContract(cfg)

	var dst map[string]any
	oversized := httptest.NewRequest(http.MethodPost, "/api/v1/x", bytes.NewReader([]byte(`{"data":"`+strings.Repeat("x", 200)+`"}`)))
	status, code, _ := DecodeStrictJSON(oversized, &dst)
	if status != http.StatusRequestEntityTooLarge || code != constants.ErrCodePayloadTooLarge {
		t.Fatalf("expected 413 PAYLOAD_TOO_LARGE, got %d %s", status, code)
	}

	cfg.Limits.MaxBodyBytes = 1 << 20
	ConfigureAPIContract(cfg)

	deep := strings.Repeat(`{"a":`, 35) + `1` + strings.Repeat(`}`, 35)
	deepReq := httptest.NewRequest(http.MethodPost, "/api/v1/x", strings.NewReader(deep))
	status, code, _ = DecodeStrictJSON(deepReq, &dst)
	if status != http.StatusBadRequest || code != constants.ErrCodeValidationFailed {
		t.Fatalf("expected 400 VALIDATION_FAILED on depth > 32, got %d %s", status, code)
	}

	bigArray := `{"items":[` + strings.Repeat("1,", 1002) + `1]}`
	arrReq := httptest.NewRequest(http.MethodPost, "/api/v1/x", strings.NewReader(bigArray))
	status, code, _ = DecodeStrictJSON(arrReq, &dst)
	if status != http.StatusBadRequest || code != constants.ErrCodeValidationFailed {
		t.Fatalf("expected 400 VALIDATION_FAILED on array > 1000 items, got %d %s", status, code)
	}
}

func TestVerifyPrincipalMatch_And_RBACPrecedence(t *testing.T) {
	sub := &authz.SubjectContext{ID: "user-1", TenantID: "tenant-1", ClientType: "user"}
	subService := &authz.SubjectContext{ID: "svc-1", TenantID: "tenant-1", ClientType: "service"}
	subReq := func(s *authz.SubjectContext, hdr, val string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/deployments", nil)
		r.Header.Set("Authorization", "Bearer tok")
		r.Header.Set(hdr, val)
		return r.WithContext(context.WithValue(r.Context(), SubjectContextKey, s))
	}

	for _, tc := range []struct {
		sub *authz.SubjectContext
		hdr string
		val string
	}{
		{sub, constants.HeaderXTenantID, "tenant-other"},
		{sub, constants.HeaderXUserID, "user-spoof"},
		{sub, constants.HeaderXClientID, "client-spoof"},
		{subService, constants.HeaderXClientID, "client-spoof"},
		{sub, constants.HeaderXAuditActorID, "actor-spoof"},
	} {
		err := VerifyPrincipalMatch(subReq(tc.sub, tc.hdr, tc.val), "")
		if err == nil {
			t.Fatalf("expected TENANT_MISMATCH for spoofed header %s=%s", tc.hdr, tc.val)
		}
		appErr, ok := sharedErrors.AsApplicationError(err)
		if !ok || appErr.StatusCode != http.StatusForbidden || appErr.CanonicalCode != constants.ErrCodeTenantMismatch {
			t.Fatalf("expected 403 TENANT_MISMATCH, got %+v", err)
		}
	}

	rbac := NewRBACMiddleware(&stubAuthz{subject: sub})
	called := false
	guarded := rbac.RequirePermission(authz.ResourceInfrastructure, authz.ActionWrite, func(w http.ResponseWriter, r *http.Request) {
		called = true
		WriteSuccessEnvelope(w, r, http.StatusOK, map[string]string{"ok": "yes"})
	})
	spoofReq := httptest.NewRequest(http.MethodPost, "/api/v1/deployments", nil)
	spoofReq.Header.Set("Authorization", "Bearer tok")
	spoofReq.Header.Set(constants.HeaderXUserID, "evil-user")
	spoofRec := httptest.NewRecorder()
	guarded.ServeHTTP(spoofRec, spoofReq)
	if called || spoofRec.Code != http.StatusForbidden {
		t.Fatalf("expected RBAC pre-handler reject 403 TENANT_MISMATCH, got called=%v status=%d", called, spoofRec.Code)
	}
}

func TestEnvelope_ProblemDetails_SortedErrors_And_405Allow(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	pageReq := WithPageMeta(req, &types.PageMeta{NextCursor: "cur-1", HasMore: true})
	rec := httptest.NewRecorder()
	WriteSuccessEnvelope(rec, pageReq, http.StatusOK, nil)

	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %s", rec.Header().Get("Cache-Control"))
	}
	var env types.ApiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if env.Meta.TraceID == "" || !strings.HasSuffix(env.Meta.Timestamp, "Z") || env.Data == nil || env.Meta.Page == nil || !env.Meta.Page.HasMore {
		t.Fatalf("unexpected envelope fields: %+v meta=%+v", env.Data, env.Meta)
	}

	errRec := httptest.NewRecorder()
	appErr := sharedErrors.NewValidationError(
		"multiple validation errors",
		sharedErrors.ProblemFieldError{Pointer: "/zField", Rule: "R2", Detail: "z bad"},
		sharedErrors.ProblemFieldError{Pointer: "/aField", Rule: "R1", Detail: "a bad"},
	)
	WriteApplicationProblem(errRec, req, appErr)
	var prob sharedErrors.ProblemDetails
	if err := json.Unmarshal(errRec.Body.Bytes(), &prob); err != nil {
		t.Fatalf("unmarshal problem: %v", err)
	}
	if len(prob.Errors) != 2 || prob.Errors[0].Pointer != "/aField" || prob.Errors[1].Pointer != "/zField" {
		t.Fatalf("expected deterministic sorted errors, got %+v", prob.Errors)
	}

	mnaRec := httptest.NewRecorder()
	WriteMethodNotAllowed(mnaRec, req, http.MethodPost, http.MethodGet)
	if mnaRec.Code != http.StatusMethodNotAllowed || mnaRec.Header().Get("Allow") == "" {
		t.Fatalf("expected 405 with Allow header, got %d allow=%q", mnaRec.Code, mnaRec.Header().Get("Allow"))
	}
}

type testIdempRecord struct {
	state, bodyHash, operationID string
	fence                        int64
	statusCode                   int
	headers                      map[string]string
	body                         []byte
	leaseUntil, expiresAt        time.Time
}

type testMemoryIdempotencyStore struct {
	mu      sync.Mutex
	records map[string]testIdempRecord
}

func newTestMemoryIdempotencyStore() *testMemoryIdempotencyStore {
	return &testMemoryIdempotencyStore{records: make(map[string]testIdempRecord)}
}

func (s *testMemoryIdempotencyStore) Acquire(_ context.Context, scope types.IdempotencyScope, cfg config.APIIdempotencyConfig) (*types.IdempotencyAcquireResult, error) {
	key := scope.PrincipalID + "|" + scope.RouteTpl + "|" + scope.Key
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, exists := s.records[key]
	if exists && existing.expiresAt.After(now) && (existing.state != constants.IdempotencyStateInProgress || existing.leaseUntil.After(now)) {
		if existing.bodyHash != scope.Fingerprint {
			return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeReused}, nil
		}
		if existing.state == constants.IdempotencyStateInProgress {
			return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeInProgress}, nil
		}
		if existing.state == constants.IdempotencyStatePendingConfirmation {
			return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomePendingConfirmation, OperationID: existing.operationID}, nil
		}
		return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeReplay, StatusCode: existing.statusCode, Headers: existing.headers, Body: existing.body}, nil
	}
	fence := existing.fence + 1
	s.records[key] = testIdempRecord{
		state: constants.IdempotencyStateInProgress, fence: fence, bodyHash: scope.Fingerprint,
		leaseUntil: now.Add(time.Duration(cfg.LeaseSeconds) * time.Second),
		expiresAt:  now.Add(time.Duration(cfg.RetentionSeconds) * time.Second),
	}
	return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeAcquired, Fence: fence}, nil
}

func (s *testMemoryIdempotencyStore) Complete(_ context.Context, in types.IdempotencyCompleteInput) {
	key := in.Scope.PrincipalID + "|" + in.Scope.RouteTpl + "|" + in.Scope.Key
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.records[key]
	if !ok || cur.fence != in.Fence {
		return
	}
	cur.state, cur.statusCode, cur.headers, cur.body, cur.operationID = constants.IdempotencyStateCompleted, in.StatusCode, in.Headers, append([]byte(nil), in.Body...), in.OperationID
	s.records[key] = cur
}

func (s *testMemoryIdempotencyStore) MarkPending(_ context.Context, scope types.IdempotencyScope, fence int64, opID string) {
	key := scope.PrincipalID + "|" + scope.RouteTpl + "|" + scope.Key
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.records[key]
	if !ok || cur.fence != fence {
		return
	}
	cur.state, cur.operationID = constants.IdempotencyStatePendingConfirmation, opID
	s.records[key] = cur
}

func (s *testMemoryIdempotencyStore) Release(_ context.Context, scope types.IdempotencyScope, fence int64) {
	key := scope.PrincipalID + "|" + scope.RouteTpl + "|" + scope.Key
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.records[key]; ok && cur.fence == fence {
		delete(s.records, key)
	}
}

func TestIdempotencyMiddleware_FullLifecycle(t *testing.T) {
	idemp := NewIdempotencyMiddlewareWithPort(newTestMemoryIdempotencyStore(), CurrentAPIConfig())
	sub := &authz.SubjectContext{ID: "user-1", TenantID: "tenant-1"}

	var calls int
	handler := idemp.WrapRequired("/api/v1/plans", func(w http.ResponseWriter, r *http.Request) {
		calls++
		if strings.Contains(r.URL.RawQuery, "failAfterEffect=1") {
			SetOperationID(r.Context(), "op_123")
			WriteProblem(w, r, http.StatusInternalServerError, constants.ErrCodeInternalError, "boom")
			return
		}
		WriteSuccessEnvelope(w, r, http.StatusCreated, map[string]int{"call": calls})
	})

	missingReq := httptest.NewRequest(http.MethodPost, "/api/v1/plans", strings.NewReader(`{"a":1}`))
	missingRec := httptest.NewRecorder()
	handler(missingRec, missingReq)
	if missingRec.Code != http.StatusBadRequest || !strings.Contains(missingRec.Body.String(), constants.ErrCodeIdempotencyKeyMissing) {
		t.Fatalf("expected 400 IDEMPOTENCY_KEY_MISSING, got %d %s", missingRec.Code, missingRec.Body.String())
	}

	makeReq := func(key, target, body string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
		r.Header.Set("Idempotency-Key", key)
		return r.WithContext(context.WithValue(r.Context(), SubjectContextKey, sub))
	}

	r1 := httptest.NewRecorder()
	handler(r1, makeReq("k-1", "/api/v1/plans", `{"a":1}`))
	r2 := httptest.NewRecorder()
	handler(r2, makeReq("k-1", "/api/v1/plans", `{"a":1}`))
	if r1.Code != http.StatusCreated || r2.Code != http.StatusCreated || calls != 1 || r2.Header().Get("X-Idempotency-Replayed") != "true" {
		t.Fatalf("expected idempotent replay without second execution: r1=%d r2=%d calls=%d", r1.Code, r2.Code, calls)
	}

	r3 := httptest.NewRecorder()
	handler(r3, makeReq("k-1", "/api/v1/plans", `{"a":2}`))
	if r3.Code != http.StatusUnprocessableEntity || !strings.Contains(r3.Body.String(), constants.ErrCodeIdempotencyKeyReused) {
		t.Fatalf("expected 422 IDEMPOTENCY_KEY_REUSED, got %d %s", r3.Code, r3.Body.String())
	}

	startedCh := make(chan struct{})
	releaseCh := make(chan struct{})
	concurrent := idemp.WrapRequired("/api/v1/plans", func(w http.ResponseWriter, r *http.Request) {
		close(startedCh)
		<-releaseCh
		WriteSuccessEnvelope(w, r, http.StatusCreated, map[string]string{"ok": "done"})
	})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		concurrent(rec, makeReq("k-concurrent", "/api/v1/plans", `{}`))
	}()
	<-startedCh
	conflictRec := httptest.NewRecorder()
	concurrent(conflictRec, makeReq("k-concurrent", "/api/v1/plans", `{}`))
	close(releaseCh)
	wg.Wait()
	if conflictRec.Code != http.StatusConflict || conflictRec.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 409 IDEMPOTENCY_IN_PROGRESS + Retry-After, got %d hdr=%v", conflictRec.Code, conflictRec.Header())
	}

	p1 := httptest.NewRecorder()
	handler(p1, makeReq("k-pending", "/api/v1/plans?failAfterEffect=1", `{}`))
	p2 := httptest.NewRecorder()
	handler(p2, makeReq("k-pending", "/api/v1/plans?failAfterEffect=1", `{}`))
	if p1.Code != http.StatusInternalServerError || p2.Code != http.StatusAccepted || !strings.Contains(p2.Body.String(), "pending_confirmation") || p2.Header().Get(constants.HeaderLocation) != "/v1/operations/op_123" {
		t.Fatalf("expected 202 pending_confirmation with Location /v1/operations/op_123, got p1=%d p2=%d loc=%q body=%s", p1.Code, p2.Code, p2.Header().Get(constants.HeaderLocation), p2.Body.String())
	}

	var unauthCalls int
	authHandler := idemp.WrapRequired("/api/v1/plans", func(w http.ResponseWriter, r *http.Request) {
		unauthCalls++
		if unauthCalls == 1 {
			WriteProblem(w, r, http.StatusForbidden, constants.ErrCodeForbidden, "denied")
			return
		}
		WriteSuccessEnvelope(w, r, http.StatusCreated, map[string]string{"ok": "yes"})
	})
	f1 := httptest.NewRecorder()
	authHandler(f1, makeReq("k-auth", "/api/v1/plans", `{}`))
	f2 := httptest.NewRecorder()
	authHandler(f2, makeReq("k-auth", "/api/v1/plans", `{}`))
	if f1.Code != http.StatusForbidden || f2.Code != http.StatusCreated || unauthCalls != 2 {
		t.Fatalf("expected 403 NOT cached as replay: f1=%d f2=%d calls=%d", f1.Code, f2.Code, unauthCalls)
	}
}

func TestPagination_SignedCursor_And_LimitValidation(t *testing.T) {
	items := []string{"id-1", "id-2", "id-3", "id-4"}
	fh := BuildFilterHash("tenant=t1")

	r1 := httptest.NewRequest(http.MethodGet, "/api/v1/plans?limit=2", nil)
	r1 = asTenant(r1, "t1")
	page1, req1, err := PaginateSlice(r1, items, func(s string) string { return s }, fh)
	if err != nil || len(page1) != 2 || page1[0] != "id-1" || page1[1] != "id-2" {
		t.Fatalf("unexpected page1: %v err=%v", page1, err)
	}
	pm1 := pageMetaFromContext(req1.Context())
	if pm1 == nil || !pm1.HasMore || pm1.NextCursor == "" {
		t.Fatalf("expected NextCursor & HasMore=true on page1, got %+v", pm1)
	}

	r2 := httptest.NewRequest(http.MethodGet, "/api/v1/plans?limit=2&cursor="+pm1.NextCursor, nil)
	r2 = asTenant(r2, "t1")
	page2, req2, err := PaginateSlice(r2, items, func(s string) string { return s }, fh)
	if err != nil || len(page2) != 2 || page2[0] != "id-3" || page2[1] != "id-4" {
		t.Fatalf("unexpected page2: %v err=%v", page2, err)
	}
	if pm2 := pageMetaFromContext(req2.Context()); pm2 == nil || pm2.HasMore {
		t.Fatalf("expected HasMore=false on final page, got %+v", pm2)
	}

	tampered := httptest.NewRequest(http.MethodGet, "/api/v1/plans?cursor="+pm1.NextCursor+"tampered", nil)
	tampered = asTenant(tampered, "t1")
	if _, _, err := PaginateSlice(tampered, items, func(s string) string { return s }, fh); err == nil {
		t.Fatalf("expected CURSOR_INVALID for tampered cursor")
	}

	wrongTenant := httptest.NewRequest(http.MethodGet, "/api/v1/plans?cursor="+pm1.NextCursor, nil)
	wrongTenant = asTenant(wrongTenant, "t2")
	_, _, wtErr := PaginateSlice(wrongTenant, items, func(s string) string { return s }, fh)
	appErr, ok := sharedErrors.AsApplicationError(wtErr)
	if !ok || appErr.CanonicalCode != constants.ErrCodeCursorInvalid {
		t.Fatalf("expected CURSOR_INVALID on cross-tenant cursor reuse, got %v", wtErr)
	}

	badLimit := httptest.NewRequest(http.MethodGet, "/api/v1/plans?limit=999", nil)
	badLimit = asTenant(badLimit, "t1")
	_, _, limErr := PaginateSlice(badLimit, items, func(s string) string { return s }, fh)
	if limErr == nil {
		t.Fatalf("expected VALIDATION_FAILED when limit > max_limit")
	}
}

func TestIdempotencyMiddleware_FailsClosedOnPostgresError(t *testing.T) {
	db, err := sql.Open("postgres", "postgres://127.0.0.1:1/bad?sslmode=disable")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	_ = db.Close()

	mw := NewIdempotencyMiddlewareWithStores(db, config.DefaultAPIConfig())
	called := false
	h := mw.WrapRequired("/api/v1/plans", func(w http.ResponseWriter, r *http.Request) {
		called = true
		WriteSuccessEnvelope(w, r, http.StatusCreated, nil)
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/plans", strings.NewReader(`{"a":1}`))
	req.Header.Set("Idempotency-Key", "k-db-down")
	rec := httptest.NewRecorder()
	h(rec, asTenant(req, "t1"))
	if called || rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), constants.ErrCodeDependencyUnavailable) {
		t.Fatalf("expected fail-closed 503 DEPENDENCY_UNAVAILABLE without handler call, got called=%v status=%d body=%s", called, rec.Code, rec.Body.String())
	}
}

func TestHasValidMutationContentType_AllowsMergePatchOnPatch(t *testing.T) {
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/items/1", strings.NewReader(`{"name":"x"}`))
	patchReq.Header.Set(constants.HeaderContentType, "application/merge-patch+json")
	if !hasValidMutationContentType(patchReq) {
		t.Fatal("expected PATCH with application/merge-patch+json to be accepted")
	}
	postReq := httptest.NewRequest(http.MethodPost, "/api/v1/items", strings.NewReader(`{"name":"x"}`))
	postReq.Header.Set(constants.HeaderContentType, "application/merge-patch+json")
	if hasValidMutationContentType(postReq) {
		t.Fatal("expected POST with application/merge-patch+json to be rejected")
	}
}

func TestVerifyHTTPAndWebhookChains_And_GzipBombAndPortErrorMapping(t *testing.T) {
	t.Cleanup(func() { ConfigureAPIContract(config.DefaultAPIConfig()) })
	cfg := config.DefaultAPIConfig()
	if err := VerifyHTTPChain(cfg); err != nil {
		t.Fatalf("VerifyHTTPChain failed: %v", err)
	}
	if err := VerifyWebhookChain(cfg); err != nil {
		t.Fatalf("VerifyWebhookChain failed: %v", err)
	}

	r := httptest.NewRequest(http.MethodGet, "/api/v1/x", nil)
	r.Header.Set(constants.HeaderXRequestID, "req-corr-test")
	meta := ExtractIngressMetadata(r)
	if meta.CorrelationID != "req-corr-test" {
		t.Fatalf("expected empty X-Correlation-Id to default to reqID, got %q", meta.CorrelationID)
	}

	smallCfg := config.DefaultAPIConfig()
	smallCfg.Limits.MaxBodyBytes = 64
	ConfigureAPIContract(smallCfg)
	var gzBuf bytes.Buffer
	gz := gzip.NewWriter(&gzBuf)
	_, _ = gz.Write([]byte(`{"data":"` + strings.Repeat("a", 200) + `"}`))
	_ = gz.Close()
	bombReq := httptest.NewRequest(http.MethodPost, "/api/v1/x", &gzBuf)
	bombReq.Header.Set("Content-Type", "application/json")
	bombReq.Header.Set("Content-Encoding", "gzip")
	var dst map[string]any
	status, code, _ := DecodeStrictJSON(bombReq, &dst)
	if status != http.StatusRequestEntityTooLarge || code != constants.ErrCodePayloadTooLarge {
		t.Fatalf("expected 413 PAYLOAD_TOO_LARGE for gzip bomb, got %d %s", status, code)
	}

	if appErr := MapErrorToApplicationError(kernel.NewPortError(kernel.PortErrorUnknown, "uncertain", nil)); appErr.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202 for PortErrorUnknown, got %+v", appErr)
	}
	if appErr := MapErrorToApplicationError(kernel.NewPortError(kernel.PortErrorInvalid, "bad", nil)); appErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500 for unmapped PortErrorInvalid, got %+v", appErr)
	}
	if appErr := MapErrorToApplicationError(kernel.NewPortError(kernel.PortErrorThrottled, "busy", nil)); appErr.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for PortErrorThrottled, got %+v", appErr)
	}
}
