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

	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"

	"internal-developer-platform/src/shared/constants"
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

func TestAPEC26_CursorNotFoundPostgres(t *testing.T) {
	patConformCursorNotFound(t, patPostgresBackend(patOpenDB(t)))
}

func TestAPEC25_TiesOnTimeAreOrderedByID(t *testing.T) {
	b := patDBBackend(t)
	tenant := patUnique("tenant-ties")
	ids := patSeed(t, b, tenant, 4)
	got, err := patService(b).ListByTenant(context.Background(), tenant, "", len(ids))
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
