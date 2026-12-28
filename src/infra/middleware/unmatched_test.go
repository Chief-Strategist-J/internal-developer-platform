package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProblemUnmatched(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /a", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	handler := ProblemUnmatched(mux, mux)
	for _, tc := range []struct {
		method, path string
		status       int
	}{{"GET", "/a", 200}, {"GET", "/nope", 404}, {"POST", "/a", 405}} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.status {
			t.Fatalf("%s %s = %d", tc.method, tc.path, rec.Code)
		}
		if tc.status != 200 && !strings.Contains(rec.Header().Get("Content-Type"), "problem+json") {
			t.Fatalf("%s %s content type %q", tc.method, tc.path, rec.Header().Get("Content-Type"))
		}
	}
}
