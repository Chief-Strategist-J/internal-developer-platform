package restv1

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sharedErrors "internal-developer-platform/src/shared/errors"
)

func TestEmitFailureReportsDeadlineNotBadRequest(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	(&RBACHandler{}).emitFailure(rec, req, fmt.Errorf("query user roles: %w", context.DeadlineExceeded), time.Time{})
	if want := sharedErrors.NewDeadlineExceededError("").StatusCode; rec.Code != want {
		t.Fatalf("status = %d, want %d", rec.Code, want)
	}
}

func TestEmitFailureHidesUnclassifiedCause(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	(&RBACHandler{}).emitFailure(rec, req, fmt.Errorf("pq: relation does not exist"), time.Time{})
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "pq:") {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}
