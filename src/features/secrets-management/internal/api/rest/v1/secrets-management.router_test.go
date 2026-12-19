package restv1

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/secrets-management/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const plainValue = "s3cr3t-value"

var tenantID string

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	var ready bool
	if err = pool.QueryRow("SELECT to_regclass('secrets_management.secrets_outbox') IS NOT NULL").Scan(&ready); err != nil || !ready {
		t.Skipf("secrets_management schema not available: %v", err)
	}
	return pool
}

type envelope struct {
	Data json.RawMessage `json:"data"`
	Code string          `json:"code"`
	Meta struct {
		Page struct {
			NextCursor string `json:"nextCursor"`
			HasMore    bool   `json:"hasMore"`
		} `json:"page"`
	} `json:"meta"`
}

type testLocalKMS struct {
	master []byte
}

func (k *testLocalKMS) Encrypt(_ context.Context, keyURI string, plaintext []byte) ([]byte, error) {
	sum := sha256.Sum256(append(append([]byte{}, k.master...), []byte(keyURI)...))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, []byte(keyURI)), nil
}

func (k *testLocalKMS) Decrypt(_ context.Context, keyURI string, ciphertext []byte) ([]byte, error) {
	sum := sha256.Sum256(append(append([]byte{}, k.master...), []byte(keyURI)...))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	return gcm.Open(nil, ciphertext[:ns], ciphertext[ns:], []byte(keyURI))
}

func newHandler(t *testing.T) *SecretsHandler {
	t.Helper()
	dev := &testLocalKMS{master: []byte("test-master-key-material-0123456789")}
	id, err := contracts.DefaultRuntime().IDs.NewID()
	if err != nil {
		t.Fatal(err)
	}
	tenantID = "tenant-" + id
	return NewSecretsHandler(service.NewSecretsService(service.Deps{
		Repo: adapters.NewPostgresAdapter(openDatabase(t)), Keys: adapters.NewKMSKeyWrap(dev), Runtime: contracts.DefaultRuntime(),
	}), 100)
}

func call(t *testing.T, handler http.HandlerFunc, method, target, body, ifMatch string) (*httptest.ResponseRecorder, envelope) {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	subject := &authz.SubjectContext{ID: "admin-1", TenantID: tenantID}
	req = req.WithContext(context.WithValue(req.Context(), middleware.SubjectContextKey, subject))
	rec := httptest.NewRecorder()
	handler(rec, req)
	if strings.Contains(rec.Body.String(), plainValue) {
		t.Fatalf("value leaked: %s", rec.Body.String())
	}
	var out envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return rec, out
}

func post(t *testing.T, handler http.HandlerFunc, body, ifMatch string) (*httptest.ResponseRecorder, envelope) {
	t.Helper()
	return call(t, handler, http.MethodPost, "/api/v1/secrets", body, ifMatch)
}

func record(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	return recorder
}

func checkSpans(t *testing.T, spans []sdktrace.ReadOnlySpan, handler, errType string) {
	t.Helper()
	exceptions, root := 0, map[string]string{}
	for _, span := range spans {
		attrs := map[string]string{}
		for _, kv := range span.Attributes() {
			attrs[string(kv.Key)] = kv.Value.Emit()
		}
		if attrs["code.file.path"] == "" || strings.Contains(attrs["code.file.path"], "infra/observability") {
			t.Fatalf("span %s has no useful code location: %q", span.Name(), attrs["code.file.path"])
		}
		for _, event := range span.Events() {
			if event.Name == "exception" {
				exceptions++
			}
		}
		if span.Name() == handler {
			root = attrs
		}
	}
	wantExceptions := 0
	if errType != "" {
		wantExceptions = 1
	}
	if root["code.file.path"] == "" || root["error.type"] != errType || exceptions != wantExceptions {
		t.Fatalf("handler %s: error.type %q want %q, exceptions %d want %d", handler, root["error.type"], errType, exceptions, wantExceptions)
	}
}

func seed(t *testing.T, h *SecretsHandler) secretView {
	t.Helper()
	if rec, _ := post(t, h.HandleRegisterKey, `{"keyUri":"dev://`+tenantID+`"}`, ""); rec.Code != http.StatusCreated {
		t.Fatalf("register key: %d %s", rec.Code, rec.Body)
	}
	rec, out := post(t, h.HandleCreate, `{"path":"db/password","value":"`+plainValue+`"}`, "")
	var created secretView
	if err := json.Unmarshal(out.Data, &created); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if !strings.HasPrefix(created.PublicID, "sec_") || rec.Header().Get("ETag") != `"1"` {
		t.Fatalf("publicId %q etag %q", created.PublicID, rec.Header().Get("ETag"))
	}
	return created
}

func TestEveryRouteTracesSuccessAndFailureOnce(t *testing.T) {
	h := newHandler(t)
	id := seed(t, h).PublicID
	newValue := `{"publicId":"` + id + `","value":"` + plainValue + `"}`
	revoke := `{"publicId":"` + id + `"}`
	cases := []struct {
		name, body, ifMatch, span, errType, code string
		handler                                  http.HandlerFunc
		status                                   int
	}{
		{"unknown field", `{"path":"a","value":"b","x":1}`, "", "create", "validation", "VALIDATION_FAILED", h.HandleCreate, 400},
		{"duplicate", `{"path":"db/password","value":"b"}`, "", "create", "conflict", "DUPLICATE_RESOURCE", h.HandleCreate, 409},
		{"no if-match", newValue, "", "put_version", "validation", "PRECONDITION_REQUIRED", h.HandlePutVersion, 428},
		{"new version", newValue, `"1"`, "put_version", "", "", h.HandlePutVersion, 200},
		{"stale if-match", newValue, `"1"`, "put_version", "conflict", "PRECONDITION_FAILED", h.HandlePutVersion, 412},
		{"unknown id", `{"publicId":"sec_none"}`, `"1"`, "revoke", "not_found", "NOT_FOUND", h.HandleRevoke, 404},
		{"revoke", revoke, `"2"`, "revoke", "", "", h.HandleRevoke, 200},
		{"revoked", newValue, `"2"`, "put_version", "rejected", "STATE_CONFLICT", h.HandlePutVersion, 409},
	}
	for _, tc := range cases {
		recorder := record(t)
		rec, out := post(t, tc.handler, tc.body, tc.ifMatch)
		if rec.Code != tc.status || out.Code != tc.code {
			t.Fatalf("%s: status %d code %q body %s", tc.name, rec.Code, out.Code, rec.Body)
		}
		checkSpans(t, recorder.Ended(), "secrets-management.api."+tc.span+".handler", tc.errType)
	}
}

func TestListPagesWithAnOpaqueCursor(t *testing.T) {
	h := newHandler(t)
	seed(t, h)
	post(t, h.HandleCreate, `{"path":"db/user","value":"b"}`, "")
	recorder := record(t)
	_, first := call(t, h.HandleList, http.MethodGet, "/api/v1/secrets?limit=1", "", "")
	checkSpans(t, recorder.Ended(), "secrets-management.api.list.handler", "")
	_, second := call(t, h.HandleList, http.MethodGet, "/api/v1/secrets?limit=1&cursor="+first.Meta.Page.NextCursor, "", "")
	if !first.Meta.Page.HasMore || second.Meta.Page.HasMore || !strings.Contains(string(second.Data), "db/user") {
		t.Fatalf("paging: %s then %s", first.Data, second.Data)
	}
	h.maxPage = 1
	if capRec, capOut := call(t, h.HandleList, http.MethodGet, "/api/v1/secrets?limit=150", "", ""); capRec.Code != http.StatusBadRequest || capOut.Code != "VALIDATION_FAILED" {
		t.Fatalf("a limit above the list cap must return 400 VALIDATION_FAILED: %d %s", capRec.Code, capRec.Body)
	}
	rec, out := call(t, h.HandleList, http.MethodGet, "/api/v1/secrets?cursor=forged.cursor", "", "")
	if rec.Code != http.StatusBadRequest || out.Code != "CURSOR_INVALID" {
		t.Fatalf("forged cursor: %d %s", rec.Code, rec.Body)
	}
}

func TestRoutesFailClosedWithoutAuthorization(t *testing.T) {
	mux := http.NewServeMux()
	NewSecretsRouter(newHandler(t), nil, nil).RegisterRoutes(mux)
	if rec, _ := post(t, mux.ServeHTTP, `{"path":"a","value":"b"}`, ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestLeaseRoutesRequireIdempotencyKeyAndListEmpty(t *testing.T) {
	h := newHandler(t)
	rec, out := post(t, h.HandleIssueLease, `{"role":"reader"}`, "")
	if rec.Code != http.StatusBadRequest || out.Code != "IDEMPOTENCY_KEY_MISSING" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("issue without key: %d %s", rec.Code, rec.Body)
	}
	if rec, _ = post(t, h.HandleRevokeLease, `{"publicId":"lease_x"}`, ""); rec.Code != http.StatusPreconditionRequired {
		t.Fatalf("revoke without If-Match: %d %s", rec.Code, rec.Body)
	}
	if rec, _ = call(t, h.HandleListLeases, http.MethodGet, "/api/v1/secrets/leases", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
}
