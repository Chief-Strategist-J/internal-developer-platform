/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK CONTROL-PLANE ADAPTER TESTS (V.3 role 13, RB-01, RB-04)

1. Purpose:
   - Proves the Prometheus drain check and the Argo CD convergence check decide from the response body,
     never from the HTTP status alone, and fail closed on empty, malformed or non-zero data.
2. Invariants:
   - Zero inline comments inside function bodies.
*/

package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
)

func serveBody(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPrometheusDrainDecidesFromSampleValue(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   bool
		fails  bool
	}{
		{"zero rate drained", 200, `{"status":"success","data":{"result":[{"value":[1,"0"]}]}}`, true, false},
		{"non-zero rate not drained", 200, `{"status":"success","data":{"result":[{"value":[1,"0.4"]}]}}`, false, false},
		{"any non-zero series not drained", 200, `{"status":"success","data":{"result":[{"value":[1,"0"]},{"value":[1,"2"]}]}}`, false, false},
		{"empty result is not drained", 200, `{"status":"success","data":{"result":[]}}`, false, false},
		{"error status is an error", 200, `{"status":"error","data":{"result":[{"value":[1,"0"]}]}}`, false, true},
		{"malformed body is an error", 200, `not json`, false, true},
		{"non-string sample is an error", 200, `{"status":"success","data":{"result":[{"value":[1,0]}]}}`, false, true},
		{"non-200 is an error", 503, `{"status":"success","data":{"result":[{"value":[1,"0"]}]}}`, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := serveBody(t, tc.status, tc.body)
			adapter := adapters.NewHTTPPrometheusSignalsAdapter(srv.URL, 2*time.Second)
			got, err := adapter.VerifyCanaryRPSZero(context.Background(), "tenant-a", "svc", "rollout-1")
			if (err != nil) != tc.fails {
				t.Fatalf("error = %v, want error: %v", err, tc.fails)
			}
			if got != tc.want {
				t.Fatalf("drained = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestArgoCDConvergenceRequiresSyncedRevisionAndHealth(t *testing.T) {
	const sha = "abc123"
	cases := []struct {
		name   string
		status int
		sha    string
		body   string
		want   bool
		fails  bool
	}{
		{"synced healthy at target", 200, sha, `{"status":{"sync":{"status":"Synced","revision":"abc123"},"health":{"status":"Healthy"}}}`, true, false},
		{"wrong revision", 200, sha, `{"status":{"sync":{"status":"Synced","revision":"def456"},"health":{"status":"Healthy"}}}`, false, false},
		{"out of sync", 200, sha, `{"status":{"sync":{"status":"OutOfSync","revision":"abc123"},"health":{"status":"Healthy"}}}`, false, false},
		{"degraded", 200, sha, `{"status":{"sync":{"status":"Synced","revision":"abc123"},"health":{"status":"Degraded"}}}`, false, false},
		{"malformed body is an error", 200, sha, `{`, false, true},
		{"empty target sha", 200, "", `{"status":{"sync":{"status":"Synced","revision":""},"health":{"status":"Healthy"}}}`, false, false},
		{"non-200 is an error", 500, sha, `{"status":{"sync":{"status":"Synced","revision":"abc123"},"health":{"status":"Healthy"}}}`, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := serveBody(t, tc.status, tc.body)
			adapter := adapters.NewHTTPArgoCDGitOpsAdapter(srv.URL, "", 2*time.Second)
			got, err := adapter.VerifyRevisionSynced(context.Background(), "tenant-a", "svc", tc.sha)
			if (err != nil) != tc.fails {
				t.Fatalf("error = %v, want error: %v", err, tc.fails)
			}
			if got != tc.want {
				t.Fatalf("converged = %v, want %v", got, tc.want)
			}
		})
	}
}
