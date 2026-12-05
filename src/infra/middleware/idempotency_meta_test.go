/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDEMPOTENCY ERROR META TEST

1. Purpose:
   - Idempotency middleware rejections use the canonical envelope with populated meta and echoed headers.
2. Invariants:
   - Zero inline comments below this header.
*/

package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"internal-developer-platform/src/shared/errors"
)

func TestWriteIdempotencyError_PopulatesMetaAndEchoHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req.Header.Set("x-request-id", "req-9")
	req.Header.Set("x-correlation-id", "corr-9")
	rec := httptest.NewRecorder()
	writeIdempotencyError(rec, req, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "idempotency key reused with different payload")

	if !strings.Contains(rec.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("expected application/problem+json content type, got %s", rec.Header().Get("Content-Type"))
	}
	var prob errors.ProblemDetails
	if err := json.Unmarshal(rec.Body.Bytes(), &prob); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if prob.RequestID != "req-9" || prob.Code != "VALIDATION_FAILED" || prob.Status != http.StatusUnprocessableEntity {
		t.Fatalf("problem not populated: %+v", prob)
	}
	if rec.Header().Get("x-request-id") != "req-9" || rec.Header().Get("x-correlation-id") != "corr-9" {
		t.Fatalf("headers not echoed: %v", rec.Header())
	}
}
