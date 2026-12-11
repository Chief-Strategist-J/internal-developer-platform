package restv1

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func TestRequireOwnIdentity(t *testing.T) {
	cases := map[string]struct {
		body string
		want int
	}{
		"no identity in body":      {`{"id":"x"}`, http.StatusOK},
		"own tenant and name":      {`{"tenantId":"tenant-a","approver":"alice"}`, http.StatusOK},
		"another tenant":           {`{"tenantId":"tenant-b"}`, http.StatusForbidden},
		"another tenant, any case": {`{"TENANTID":"tenant-b"}`, http.StatusForbidden},
		"another approver":         {`{"approver":"bob"}`, http.StatusForbidden},
		"trailing data":            {`{"approver":"bob"} junk`, http.StatusForbidden},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			seen := ""
			next := func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				seen = string(raw)
			}
			sub := &authz.SubjectContext{ID: "alice", TenantID: "tenant-a"}
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			req = req.WithContext(context.WithValue(req.Context(), middleware.SubjectContextKey, sub))
			rec := httptest.NewRecorder()

			requireOwnIdentity(next)(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			if tc.want == http.StatusOK && seen != tc.body {
				t.Fatalf("handler read %q, want %q", seen, tc.body)
			}
		})
	}
}
