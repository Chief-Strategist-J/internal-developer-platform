package restv1

import (
	"context"

	"database/sql"
	"encoding/json"

	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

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
