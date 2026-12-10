/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION REST TEST SUITE (V.3 role 14)

1. Purpose:
   - The real handler and router over the in-memory repository: envelope and meta, echoed headers, closed schema,
     status mapping (201, 200, 400, 404, 405, 409, 422) and the publish gate.
2. Invariants:
   - Zero inline comments below this header.
*/

package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	restv1 "internal-developer-platform/src/features/cost-allocation/internal/api/rest/v1"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/cost-allocation/internal/service"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

func newCostMux() *http.ServeMux {
	mux := http.NewServeMux()
	handler := restv1.NewCostAllocationHandler(service.NewCostAllocationService(adapters.NewMemoryRepositoryAdapter()))
	restv1.NewCostAllocationRouter(handler, nil, nil, "").RegisterRoutes(mux)
	return mux
}

func call(mux *http.ServeMux, method, path string, body []byte) (*httptest.ResponseRecorder, types.ApiResponse) {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("x-request-id", "req-1")
	req.Header.Set("x-correlation-id", "corr-1")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var env types.ApiResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return rec, env
}

func TestRest_CreateRunReturns201WithEnvelopeAndEchoedHeaders(t *testing.T) {
	mux := newCostMux()
	body, _ := json.Marshal(compliantInput())
	rec, env := call(mux, http.MethodPost, "/api/v1/cost-allocation/runs", body)
	if rec.Code != http.StatusCreated || !env.Success || env.Meta.RequestID != "req-1" || env.Meta.Timestamp == "" {
		t.Fatalf("unexpected response %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("x-correlation-id") != "corr-1" {
		t.Fatalf("headers not echoed: %v", rec.Header())
	}
}

func TestRest_WireMoneyIsStringSerialized(t *testing.T) {
	body, _ := json.Marshal(compliantInput())
	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatal(err)
	}
	invoice := raw["invoice"].(map[string]interface{})
	if invoice["netMinor"] != "25300" {
		t.Fatalf("expected string-serialized minor units, got %v", invoice["netMinor"])
	}
}

func TestRest_RunLifecycleGetReplayPublish(t *testing.T) {
	mux := newCostMux()
	body, _ := json.Marshal(compliantInput())
	call(mux, http.MethodPost, "/api/v1/cost-allocation/runs", body)
	if rec, _ := call(mux, http.MethodGet, "/api/v1/cost-allocation/runs/run-2026-10", nil); rec.Code != http.StatusOK {
		t.Fatalf("get: %d", rec.Code)
	}
	if rec, env := call(mux, http.MethodPost, "/api/v1/cost-allocation/runs/run-2026-10:replay", nil); rec.Code != http.StatusOK || !env.Success {
		t.Fatalf("replay: %d %s", rec.Code, rec.Body.String())
	}
	if rec, _ := call(mux, http.MethodPost, "/api/v1/cost-allocation/runs/run-2026-10:publish", nil); rec.Code != http.StatusOK {
		t.Fatalf("publish: %d", rec.Code)
	}
	if rec, _ := call(mux, http.MethodPost, "/api/v1/cost-allocation/runs/run-2026-10:publish", nil); rec.Code != http.StatusConflict {
		t.Fatalf("second publish must conflict, got %d", rec.Code)
	}
}

func TestRest_ErrorMapping(t *testing.T) {
	mux := newCostMux()
	if rec, _ := call(mux, http.MethodPost, "/api/v1/cost-allocation/runs", []byte(`{"runId":"x","unexpected":true}`)); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field must be 400, got %d", rec.Code)
	}
	if rec, _ := call(mux, http.MethodGet, "/api/v1/cost-allocation/runs/ghost", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing run must be 404, got %d", rec.Code)
	}
	if rec, _ := call(mux, http.MethodDelete, "/api/v1/cost-allocation/runs", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE collection must be 405, got %d", rec.Code)
	}
	bad := compliantInput()
	bad.Lines[0].Currency = "EUR"
	body, _ := json.Marshal(bad)
	var prob sharedErrors.ProblemDetails
	if rec, _ := call(mux, http.MethodPost, "/api/v1/cost-allocation/runs", body); rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &prob) != nil || prob.Code == "" {
		t.Fatalf("mixed currency must be rejected with ProblemDetails, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRest_BlockedStatementCannotPublishViaApi(t *testing.T) {
	mux := newCostMux()
	input := compliantInput()
	input.RunID, input.Invoice.NetMinor = "run-blocked", 1
	body, _ := json.Marshal(input)
	call(mux, http.MethodPost, "/api/v1/cost-allocation/runs", body)
	if rec, _ := call(mux, http.MethodPost, "/api/v1/cost-allocation/runs/run-blocked:publish", nil); rec.Code != http.StatusConflict {
		t.Fatalf("blocked statement must not publish, got %d", rec.Code)
	}
}
