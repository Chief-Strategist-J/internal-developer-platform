/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL REST CONTRACT TESTS (AP-06, AP-21, AP-50, API-EC-25..28)

 1. Role:
    - Drives GET /api/v1/audit/events through the real RBAC middleware and router: authorization matrix,
    closed query schema, limit and cursor validation, envelope, error mapping and OpenAPI parity.
 2. Invariants:
    - Negative cases come first. Postgres variants skip without DATABASE_URL.
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	restv1 "internal-developer-platform/src/features/platform-audit-trail/internal/api/rest/v1"
	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const (
	patTokenReader   = "reader"
	patTokenNoAudit  = "no-audit"
	patTraceID       = "4bf92f3577b34da6a3ce929d0e0e4736"
	patLeakMarker    = "pq: password authentication failed for user svc"
	patPropertyPages = 2
	patPropertyRows  = 9
	patPropertySeeds = 5
	patSeedBase      = 20261212
)

type patAuthorizer struct {
	authz.Authorizer
	subjects map[string]authz.SubjectContext
}

func (a patAuthorizer) AuthenticateAndAuthorizeHTTP(_ context.Context, token string, req authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	sub, ok := a.subjects[token]
	if !ok {
		return nil, sharedErrors.NewUnauthorizedError("unknown token")
	}
	for _, p := range sub.Permissions {
		if p.Resource == req.Resource && p.Action == req.Action {
			return &sub, nil
		}
	}
	return nil, sharedErrors.NewForbiddenError("permission denied")
}

func (patAuthorizer) VerifyImpersonation(context.Context, bool, bool, bool) error { return nil }

func (patAuthorizer) VerifyDelegationScope(context.Context, bool, string, string) error { return nil }

func patAuth(tenant string) patAuthorizer {
	read := authz.Permission{Resource: authz.ResourceAudit, Action: authz.ActionRead}
	other := authz.Permission{Resource: authz.ResourceAudit, Action: authz.ActionAll}
	return patAuthorizer{subjects: map[string]authz.SubjectContext{
		patTokenReader:  {ID: "reader-" + tenant, TenantID: tenant, Permissions: []authz.Permission{read}},
		patTokenNoAudit: {ID: "noaudit-" + tenant, TenantID: tenant, Permissions: []authz.Permission{{Resource: authz.ResourceAll, Action: authz.ActionRead}, other}},
	}}
}

type patListPort struct {
	mu  sync.Mutex
	err error
}

func (p *patListPort) ListByTenant(context.Context, string, string, int) ([]contracts.AuditEvent, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return nil, p.err
}

func patMux(port restv1.AuditPort, tenant string) *http.ServeMux {
	mux := http.NewServeMux()
	rbac := middleware.NewRBACMiddleware(patAuth(tenant))
	restv1.NewAuditRouter(restv1.NewAuditHandler(port), rbac).RegisterRoutes(mux)
	return mux
}

func patCall(mux *http.ServeMux, token, query string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, constants.EndpointAuditEvents+query, nil)
	if token != "" {
		req.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+token)
	}
	req.Header.Set(constants.HeaderTraceparent, "00-"+patTraceID+"-00f067aa0ba902b7-01")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

type patProblem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	Code      string `json:"code"`
	Retryable *bool  `json:"retryable"`
	Errors    []struct {
		Pointer string `json:"pointer"`
		Rule    string `json:"rule"`
	} `json:"errors"`
}

func patExpectProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) patProblem {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d want %d body %s", rec.Code, status, rec.Body.String())
	}
	if ct := rec.Header().Get(constants.HeaderContentType); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("content type %q", ct)
	}
	var p patProblem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("problem body: %v", err)
	}
	if p.Type == "" || p.Title == "" || p.Detail == "" || p.Retryable == nil || p.Status != status || p.Code != code {
		t.Fatalf("invalid problem details %+v want code %s", p, code)
	}
	for _, leak := range []string{patLeakMarker, "goroutine", "SELECT ", "/src/"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Fatalf("problem leaks %q: %s", leak, rec.Body.String())
		}
	}
	return p
}

func patSeed(t *testing.T, b patBackend, tenant string, n int) []string {
	t.Helper()
	svc := patService(b)
	var ids []string
	for range n {
		ev := patValidEvent(t, tenant)
		if err := patRecord(t, svc, b, ev); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, ev.ID)
	}
	if _, err := svc.RelayPending(context.Background(), contracts.DefaultRelayBatchSize); err != nil {
		t.Fatal(err)
	}
	return ids
}

func patListMux(t *testing.T, tenant string, rows int) (*http.ServeMux, []string) {
	b := patMemoryBackend()
	ids := patSeed(t, b, tenant, rows)
	return patMux(patService(b), tenant), ids
}

func TestAP98_AuthorizationMatrixThroughRealMiddleware(t *testing.T) {
	mux, _ := patListMux(t, "tenant-authz", 1)
	cases := []struct {
		name   string
		token  string
		hdr    map[string]string
		status int
		code   string
	}{
		{"no token", "", nil, http.StatusUnauthorized, "UNAUTHENTICATED"},
		{"unknown token", "bogus", nil, http.StatusUnauthorized, "UNAUTHENTICATED"},
		{"no audit read", patTokenNoAudit, nil, http.StatusForbidden, "FORBIDDEN"},
		{"tenant header mismatch", patTokenReader, map[string]string{constants.HeaderXTenantID: "tenant-other"}, http.StatusForbidden, constants.ErrCodeTenantMismatch},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			patExpectProblem(t, patCall(mux, tc.token, "", tc.hdr), tc.status, tc.code)
		})
	}
	if rec := patCall(mux, patTokenReader, "", map[string]string{constants.HeaderXTenantID: "tenant-authz"}); rec.Code != http.StatusOK {
		t.Fatalf("audit read with matching tenant header: %d %s", rec.Code, rec.Body.String())
	}
}

func TestAP06_ClosedQuerySchema(t *testing.T) {
	mux, _ := patListMux(t, "tenant-closed", 1)
	cases := map[string]string{
		"unknown param":   "?offset=3",
		"unknown + valid": "?limit=2&tenant=other",
		"repeated limit":  "?limit=2&limit=3",
		"repeated cursor": "?cursor=a&cursor=b",
	}
	for name, query := range cases {
		t.Run(name, func(t *testing.T) {
			p := patExpectProblem(t, patCall(mux, patTokenReader, query, nil), http.StatusBadRequest, constants.ErrCodeValidationFailed)
			if len(p.Errors) != 1 || !strings.HasPrefix(p.Errors[0].Pointer, contracts.QueryPointerPrefix) || p.Errors[0].Rule != contracts.RuleClosedSchema {
				t.Fatalf("pointer missing: %+v", p.Errors)
			}
		})
	}
}

func TestAPEC28_LimitIsValidatedNeverCapped(t *testing.T) {
	mux, _ := patListMux(t, "tenant-limit", 3)
	maxLimit := middleware.CurrentAPIConfig().Page.MaxLimit
	for _, limit := range []string{"0", "-1", "abc", "1.5", strconv.Itoa(maxLimit + 1), strconv.Itoa(maxLimit * 10)} {
		patExpectProblem(t, patCall(mux, patTokenReader, "?limit="+limit, nil), http.StatusBadRequest, constants.ErrCodeValidationFailed)
	}
	if rec := patCall(mux, patTokenReader, "?limit="+strconv.Itoa(maxLimit), nil); rec.Code != http.StatusOK {
		t.Fatalf("limit at max: %d", rec.Code)
	}
}

func patPageOf(t *testing.T, rec *httptest.ResponseRecorder) patPage {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var page patPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	return page
}

func patCursor(t *testing.T, tenant string) string {
	t.Helper()
	mux, _ := patListMux(t, tenant, 3)
	page := patPageOf(t, patCall(mux, patTokenReader, "?limit=1", nil))
	if page.Meta.Page.NextCursor == "" {
		t.Fatal("expected a next cursor")
	}
	return page.Meta.Page.NextCursor
}

func TestAPEC26_InvalidCursorsAreRejected(t *testing.T) {
	const tenant = "tenant-cursor"
	mux, _ := patListMux(t, tenant, 3)
	valid := patPageOf(t, patCall(mux, patTokenReader, "?limit=1", nil)).Meta.Page.NextCursor
	payload, sig, _ := strings.Cut(valid, ".")
	tampered := map[bool]string{true: "B", false: "A"}[strings.HasPrefix(payload, "A")] + payload[1:] + "." + sig
	hash := middleware.BuildFilterHash(restv1.ListFilterName)
	cases := map[string]string{
		"tampered mac":      tampered,
		"malformed":         "not-a-cursor",
		"other filter":      middleware.EncodeCursor(tenant, middleware.BuildFilterHash("other-filter"), contracts.ListSortKey, "x"),
		"other tenant":      middleware.EncodeCursor("tenant-foreign", hash, contracts.ListSortKey, "x"),
		"other sort order":  middleware.EncodeCursor(tenant, hash, "id", "x"),
		"event not found":   middleware.EncodeCursor(tenant, hash, contracts.ListSortKey, "0194f3a0-0000-7000-8000-000000000000"),
		"foreign tenant id": patCursor(t, "tenant-cursor-foreign"),
	}
	for name, cursor := range cases {
		t.Run(name, func(t *testing.T) {
			patExpectProblem(t, patCall(mux, patTokenReader, "?cursor="+cursor, nil), http.StatusBadRequest, constants.ErrCodeCursorInvalid)
		})
	}
}

func TestAPEC12_StoreFailureAndUnexpectedErrorMapping(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		code   string
		retry  bool
	}{
		{"store unavailable", contracts.ToPortError(contracts.ErrStoreDisabled), http.StatusServiceUnavailable, constants.ErrCodeDependencyUnavailable, true},
		{"port unavailable", kernel.NewPortError(kernel.PortErrorUnavailable, patLeakMarker, errors.New(patLeakMarker)), http.StatusServiceUnavailable, constants.ErrCodeDependencyUnavailable, true},
		{"unexpected plain error", errors.New(patLeakMarker), http.StatusInternalServerError, constants.ErrCodeInternalError, false},
		{"port internal", kernel.NewPortError(kernel.PortErrorInternal, patLeakMarker, errors.New(patLeakMarker)), http.StatusInternalServerError, constants.ErrCodeInternalError, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := patCall(patMux(&patListPort{err: tc.err}, "tenant-fail"), patTokenReader, "", nil)
			p := patExpectProblem(t, rec, tc.status, tc.code)
			if *p.Retryable != tc.retry {
				t.Fatalf("retryable %v want %v", *p.Retryable, tc.retry)
			}
			if tc.status == http.StatusServiceUnavailable && rec.Header().Get(constants.HeaderRetryAfter) == "" {
				t.Fatal("503 must carry Retry-After")
			}
		})
	}
}

func TestAPEC12_RequestDeadlineIs504(t *testing.T) {
	mux := patMux(&patListPort{err: context.DeadlineExceeded}, "tenant-deadline")
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, constants.EndpointAuditEvents, nil).WithContext(ctx)
	req.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+patTokenReader)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	patExpectProblem(t, rec, http.StatusGatewayTimeout, constants.ErrCodeDeadlineExceeded)
}

func TestAP50_SuccessEnvelope(t *testing.T) {
	mux, ids := patListMux(t, "tenant-envelope", 3)
	rec := patCall(mux, patTokenReader, "?limit=2", nil)
	page := patPageOf(t, rec)
	if len(page.Data) != 2 || !page.Meta.Page.HasMore || page.Meta.Page.NextCursor == "" {
		t.Fatalf("page %+v of %v", page, ids)
	}
	if rec.Header().Get(constants.HeaderCacheControl) != constants.CacheControlNoStore || len(rec.Header().Get(constants.HeaderXTraceID)) != len(patTraceID) {
		t.Fatalf("headers %v", rec.Header())
	}
	var env struct {
		Success    bool `json:"success"`
		StatusCode int  `json:"statusCode"`
		Meta       struct {
			TraceID   string `json:"traceId"`
			RequestID string `json:"requestId"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if !env.Success || env.StatusCode != http.StatusOK || env.Meta.TraceID != rec.Header().Get(constants.HeaderXTraceID) || env.Meta.RequestID == "" {
		t.Fatalf("envelope %+v", env)
	}
}

func TestAP50_ErrorResponsesCarryTraceHeaders(t *testing.T) {
	mux, _ := patListMux(t, "tenant-trace", 1)
	rec := patCall(mux, patTokenReader, "?limit=0", nil)
	if len(rec.Header().Get(constants.HeaderXTraceID)) != len(patTraceID) || rec.Header().Get(constants.HeaderCacheControl) != constants.CacheControlNoStore {
		t.Fatalf("error headers %v", rec.Header())
	}
}

func patWalkWithInserts(t *testing.T, b patBackend, tenant string, rng *rand.Rand, preexisting map[string]bool) {
	svc := patService(b)
	mux := patMux(svc, tenant)
	seen := map[string]int{}
	query := "?limit=" + strconv.Itoa(patPropertyPages)
	for {
		page := patPageOf(t, patCall(mux, patTokenReader, query, nil))
		for _, ev := range page.Data {
			seen[ev.ID]++
		}
		for range patPropertyPages {
			ev := patValidEvent(t, tenant)
			ev.Time = ev.Time.Add(time.Duration(rng.Intn(patPropertyRows*2)-patPropertyRows) * time.Second)
			if err := patRecord(t, svc, b, ev); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := svc.RelayPending(context.Background(), contracts.DefaultRelayBatchSize); err != nil {
			t.Fatal(err)
		}
		if !page.Meta.Page.HasMore {
			break
		}
		query = "?limit=" + strconv.Itoa(patPropertyPages) + "&cursor=" + page.Meta.Page.NextCursor
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("event %s returned %d times", id, n)
		}
	}
	for id := range preexisting {
		if seen[id] != 1 {
			t.Fatalf("pre-existing event %s returned %d times", id, seen[id])
		}
	}
}

func patConformConcurrentInserts(t *testing.T, mk func() patBackend) {
	for seed := range patPropertySeeds {
		rng := rand.New(rand.NewSource(patSeedBase + int64(seed)))
		b := mk()
		tenant := "tenant-prop-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + strconv.Itoa(seed)
		pre := map[string]bool{}
		for _, id := range patSeed(t, b, tenant, patPropertyRows) {
			pre[id] = true
		}
		patWalkWithInserts(t, b, tenant, rng, pre)
	}
}

func TestAPEC25_ConcurrentInsertsNeverDuplicateOrSkipMemory(t *testing.T) {
	patConformConcurrentInserts(t, patMemoryBackend)
}

func TestAPEC25_ConcurrentInsertsNeverDuplicateOrSkipPostgres(t *testing.T) {
	pool := patOpenDB(t)
	patConformConcurrentInserts(t, func() patBackend { return patPostgresBackend(pool) })
}

func patConformCursorNotFound(t *testing.T, b patBackend) {
	tenant := "tenant-cnf-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	patSeed(t, b, tenant, 1)
	other := patSeed(t, b, tenant+"-other", 1)
	for _, after := range []string{"0194f3a0-0000-7000-8000-000000000000", other[0]} {
		_, err := patService(b).ListByTenant(context.Background(), tenant, after, 1)
		if !errors.Is(err, contracts.ErrCursorNotFound) {
			t.Fatalf("cursor %q: want ErrCursorNotFound got %v", after, err)
		}
	}
	if _, err := patService(b).ListByTenant(context.Background(), tenant, "", 1); err != nil {
		t.Fatalf("empty cursor: %v", err)
	}
}

func TestAPEC26_CursorNotFoundMemory(t *testing.T) { patConformCursorNotFound(t, patMemoryBackend()) }

func TestAPEC26_CursorNotFoundPostgres(t *testing.T) {
	patConformCursorNotFound(t, patPostgresBackend(patOpenDB(t)))
}

func TestAPEC25_TiesOnTimeAreOrderedByID(t *testing.T) {
	b := patMemoryBackend()
	ids := patSeed(t, b, "tenant-ties", 4)
	got, err := patService(b).ListByTenant(context.Background(), "tenant-ties", "", len(ids))
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, ev := range got {
		order = append(order, ev.ID)
	}
	if !slices.IsSorted(order) || len(order) != len(ids) {
		t.Fatalf("ties must be ordered by id: %v", order)
	}
}

type patParam struct {
	Name   string `yaml:"name"`
	Schema struct {
		Default int `yaml:"default"`
		Maximum int `yaml:"maximum"`
	} `yaml:"schema"`
}

type patOpenAPI struct {
	Paths map[string]map[string]struct {
		Parameters []patParam `yaml:"parameters"`
		Responses  map[string]struct {
			Headers map[string]any `yaml:"headers"`
		} `yaml:"responses"`
	} `yaml:"paths"`
}

func patLoadYAML(t *testing.T, into any, parts ...string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	if err = yaml.Unmarshal(raw, into); err != nil {
		t.Fatal(err)
	}
}

func TestAG02_RouteMatchesOpenAPI(t *testing.T) {
	var spec patOpenAPI
	patLoadYAML(t, &spec, "..", "..", "..", "api", "contracts", "openapi", "platform-audit-trail", "v1", "openapi.yaml")
	var cfg struct {
		API struct {
			Page struct {
				DefaultLimit int `yaml:"default_limit"`
				MaxLimit     int `yaml:"max_limit"`
			} `yaml:"page"`
		} `yaml:"api"`
	}
	patLoadYAML(t, &cfg, "..", "..", "..", "..", "config", "default.yaml")
	ops, ok := spec.Paths[constants.EndpointAuditEvents]
	if !ok || len(ops) != 1 || ops["get"].Responses == nil {
		t.Fatalf("openapi must document exactly GET %s", constants.EndpointAuditEvents)
	}
	get := ops["get"]
	for _, p := range get.Parameters {
		if p.Name == contracts.QueryParamLimit && (p.Schema.Default != cfg.API.Page.DefaultLimit || p.Schema.Maximum != cfg.API.Page.MaxLimit) {
			t.Fatalf("limit default/max %d/%d differ from api.page %+v", p.Schema.Default, p.Schema.Maximum, cfg.API.Page)
		}
	}
	for _, name := range contracts.ListQueryParams {
		if !slices.ContainsFunc(get.Parameters, func(p patParam) bool {
			return p.Name == name
		}) {
			t.Fatalf("query parameter %s is not documented", name)
		}
	}
	for _, status := range []string{"200", "400", "401", "403", "405", "429", "500", "503", "504"} {
		resp, ok := get.Responses[status]
		if !ok {
			t.Fatalf("status %s is not documented", status)
		}
		for _, h := range []string{"X-Trace-Id", "X-Request-Id", "Cache-Control"} {
			if _, ok = resp.Headers[h]; !ok {
				t.Fatalf("status %s lacks header %s", status, h)
			}
		}
	}
	for _, status := range []string{"429", "503"} {
		if _, ok = get.Responses[status].Headers["Retry-After"]; !ok {
			t.Fatalf("status %s lacks Retry-After", status)
		}
	}
	mux, _ := patListMux(t, "tenant-parity", 1)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, constants.EndpointAuditEvents, nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s must be 405, got %d", method, rec.Code)
		}
	}
}
