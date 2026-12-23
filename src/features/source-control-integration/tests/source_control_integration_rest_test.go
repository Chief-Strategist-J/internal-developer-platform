/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL REST V1 INTEGRATION TESTS (AP-95, H-31, I-50)

 1. Role:
    - Exercises RBAC fail-closed (503), Idempotency-Key enforcement, If-Match (428/412), strict JSON unknown field rejection, GitHub explorer REST flow, and H-31 vendor 401 -> 503 mapping.
 2. Invariants:
    - Uses the Postgres adapter + httptest GitHub server + fake Authorizer; never calls external hosts. Zero inline comments below this header.
*/
package tests

import (
	"bytes"

	"encoding/json"
	"net/http"
	"net/http/httptest"
)

func doAuthJSON(mux *http.ServeMux, method, path, idemp, ifMatch string, body any) *httptest.ResponseRecorder {
	var raw bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&raw).Encode(body)
	}
	req := httptest.NewRequest(method, path, &raw)
	req.Header.Set("Authorization", "Bearer dev-jwt")
	req.Header.Set("Content-Type", "application/json")
	if idemp != "" {
		req.Header.Set("Idempotency-Key", idemp)
	}
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}
