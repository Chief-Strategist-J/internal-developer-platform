package observability_test

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/XSAM/otelsql"
	_ "github.com/lib/pq"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/infra/observability/tempotest"
)

const testFile = "src/infra/observability/trace_e2e_test.go"

func nextLine() string {
	_, _, line, _ := runtime.Caller(1)
	return strconv.Itoa(line + 1)
}

func serve(t *testing.T, mux *http.ServeMux) string {
	t.Helper()
	listener, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatal(err)
	}
	chain := middleware.ContractChain(config.DefaultAPIConfig(), observability.Routed(mux))
	server := &http.Server{Handler: middleware.Recover(observability.IngressTelemetryMiddleware(chain))}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	return "http://" + listener.Addr().String()
}

func call(t *testing.T, url string, want int) string {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != want {
		t.Fatalf("%s = %d, want %d", url, res.StatusCode, want)
	}
	return res.Header.Get("X-Trace-Id")
}

func TestExportedRequestTraceFollowsTheContract(t *testing.T) {
	env := tempotest.Env(t, os.Getenv, "OTEL_EXPORTER_OTLP_ENDPOINT", "TEMPO_URL", "DATABASE_URL")
	observability.SetBuildInfo("e2e-version", "e2e-revision")
	_, shutdown, err := observability.InitTracer("tracing-contract-e2e", env[0])
	if err != nil {
		t.Fatal(err)
	}
	pool, err := otelsql.Open("postgres", env[2])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()

	var repositoryLine, serviceLine string
	handler := func(w http.ResponseWriter, r *http.Request) {
		serviceLine = nextLine()
		err := observability.WithSpan(r.Context(), "e2e.service.get", func(ctx context.Context) error {
			repositoryLine = nextLine()
			return observability.WithSpan(ctx, "e2e.repository.get", func(ctx context.Context) error {
				var found sql.NullInt64
				return pool.QueryRowContext(ctx, "SELECT 1 WHERE false").Scan(&found)
			})
		})
		if err != sql.ErrNoRows {
			t.Errorf("helpers must return the driver error unchanged, got %v", err)
		}
		w.WriteHeader(http.StatusNotFound)
	}
	mux := http.NewServeMux()
	handlerLine := nextLine()
	mux.HandleFunc("GET /e2e/items/{id}", instrument.TracedHandler("e2e.items.handler", handler))
	mux.HandleFunc("GET /e2e/tenant/{id}", middleware.RequireTenantScope(handler))
	base := serve(t, mux)
	served := call(t, base+"/e2e/items/42", http.StatusNotFound)
	denied := call(t, base+"/e2e/tenant/42", http.StatusUnauthorized)
	if err := shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}

	spans := tempotest.Trace(t, env[1], served, "GET /e2e/items/{id}", "middleware.recover", "middleware.deadline",
		"middleware.limits", "e2e.items.handler", "e2e.service.get", "e2e.repository.get")
	root := spans["GET /e2e/items/{id}"]
	if root.Attrs["error.type"] != "not_found" || root.Resource["service.version"] != "e2e-version" || root.Resource["app.build.revision"] != "e2e-revision" {
		t.Errorf("root = %v resource = %v", root.Attrs, root.Resource)
	}
	for name, s := range spans {
		t.Logf("%s %s:%s exceptions=%d", name, s.Attrs["code.file.path"], s.Attrs["code.line.number"], len(s.Exceptions))
		if s.Attrs["code.function.name"] == "" || s.Attrs["code.file.path"] == "" || s.Attrs["code.line.number"] == "" {
			t.Errorf("%s has no code location: %v", name, s.Attrs)
		}
		if strings.HasPrefix(name, "middleware.") && s.ParentID != root.ID {
			t.Errorf("%s must be a direct child of the server span", name)
		}
	}
	for name, line := range map[string]string{"e2e.items.handler": handlerLine, "e2e.service.get": serviceLine, "e2e.repository.get": repositoryLine} {
		if got := spans[name].Attrs; got["code.file.path"] != testFile || got["code.line.number"] != line {
			t.Errorf("%s location %s:%s, want line %s", name, got["code.file.path"], got["code.line.number"], line)
		}
	}
	origin, parent := spans["e2e.repository.get"], spans["e2e.service.get"]
	if len(origin.Exceptions) != 1 || !strings.Contains(origin.Exceptions[0]["exception.stacktrace"], testFile) || origin.Attrs["app.error.fingerprint"] == "" {
		t.Errorf("origin = %v events = %v", origin.Attrs, origin.Exceptions)
	}
	if len(parent.Exceptions) != 0 || parent.Attrs["app.error.origin_span_id"] != origin.ID {
		t.Errorf("parent = %v events = %d, origin %s", parent.Attrs, len(parent.Exceptions), origin.ID)
	}

	rejected := tempotest.Trace(t, env[1], denied, "GET /e2e/tenant/{id}", "middleware.tenant")
	if got := rejected["middleware.tenant"].Attrs["error.type"]; got != "denied" {
		t.Errorf("tenant step error.type = %q", got)
	}
}
