package restv1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type stubSecretsPort struct {
	listSecretsErr error
	listLeasesErr  error
	issueLeaseErr  error
}

func (s *stubSecretsPort) CreateDatabaseRole(context.Context, contracts.RoleCommand) (contracts.DatabaseRole, error) {
	return contracts.DatabaseRole{}, nil
}

func (s *stubSecretsPort) IssueLease(context.Context, contracts.IssueCommand) (contracts.IssuedLease, error) {
	return contracts.IssuedLease{}, s.issueLeaseErr
}

func (s *stubSecretsPort) RetrievePassword(context.Context, contracts.RetrieveCommand) (contracts.SecretValue, error) {
	return contracts.SecretValue{}, nil
}

func (s *stubSecretsPort) RenewLease(context.Context, contracts.LeaseRef) (contracts.Lease, error) {
	return contracts.Lease{}, nil
}

func (s *stubSecretsPort) RevokeLease(context.Context, contracts.LeaseRef) (contracts.Lease, error) {
	return contracts.Lease{}, nil
}

func (s *stubSecretsPort) ListLeases(context.Context, contracts.LeaseQuery) ([]contracts.Lease, error) {
	return nil, s.listLeasesErr
}

func (s *stubSecretsPort) RegisterTenantKey(context.Context, contracts.KeyCommand) error {
	return nil
}

func (s *stubSecretsPort) CreateSecret(context.Context, contracts.WriteCommand) (contracts.Secret, error) {
	return contracts.Secret{}, nil
}

func (s *stubSecretsPort) PutVersion(context.Context, contracts.WriteCommand) (contracts.Secret, error) {
	return contracts.Secret{}, nil
}

func (s *stubSecretsPort) RevokeSecret(context.Context, contracts.SecretRef) error {
	return nil
}

func (s *stubSecretsPort) ListSecrets(context.Context, contracts.ListQuery) ([]contracts.Secret, error) {
	return nil, s.listSecretsErr
}

func callStub(t *testing.T, handler http.HandlerFunc, method, target, body string, headers map[string]string) (*httptest.ResponseRecorder, sharedErrors.ProblemDetails) {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	sub := &authz.SubjectContext{ID: "admin-1", TenantID: "tenant-1"}
	req = req.WithContext(context.WithValue(req.Context(), middleware.SubjectContextKey, sub))
	rec := httptest.NewRecorder()
	handler(rec, req)
	var prob sharedErrors.ProblemDetails
	if err := json.Unmarshal(rec.Body.Bytes(), &prob); err != nil {
		t.Fatalf("unmarshal response %q: %v", rec.Body.String(), err)
	}
	return rec, prob
}

func assertLimitRejected(t *testing.T, rec *httptest.ResponseRecorder, prob sharedErrors.ProblemDetails) {
	t.Helper()
	if rec.Code != http.StatusBadRequest || prob.Code != "VALIDATION_FAILED" {
		t.Fatalf("want 400 VALIDATION_FAILED, got %d %s (%s)", rec.Code, prob.Code, rec.Body.String())
	}
	if len(prob.Errors) == 0 || prob.Errors[0].Pointer != "#/limit" {
		t.Fatalf("want errors[].pointer=#/limit, got %+v", prob.Errors)
	}
}

func TestAPIEC28_ListSecretsAndLeasesLimitValidation(t *testing.T) {
	h := NewSecretsHandler(&stubSecretsPort{}, 100)
	endpoints := []struct {
		name    string
		path    string
		handler http.HandlerFunc
	}{
		{"secrets", "/api/v1/secrets", h.HandleList},
		{"leases", "/api/v1/secrets/leases", h.HandleListLeases},
	}
	for _, ep := range endpoints {
		t.Run(ep.name+"/omitted", func(t *testing.T) {
			rec, _ := callStub(t, ep.handler, http.MethodGet, ep.path, "", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("want 200, got %d %s", rec.Code, rec.Body.String())
			}
		})
		t.Run(ep.name+"/at_max", func(t *testing.T) {
			rec, _ := callStub(t, ep.handler, http.MethodGet, ep.path+"?limit=100", "", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("want 200, got %d %s", rec.Code, rec.Body.String())
			}
		})
		for _, limit := range []string{"101", "150", "250", "0"} {
			t.Run(ep.name+"/invalid_"+limit, func(t *testing.T) {
				rec, prob := callStub(t, ep.handler, http.MethodGet, ep.path+"?limit="+limit, "", nil)
				assertLimitRejected(t, rec, prob)
			})
		}
	}
}

func TestAP32_SecretsDeadlineExceededMapsTo504(t *testing.T) {
	cases := []struct {
		name string
		port *stubSecretsPort
		call func(*SecretsHandler) (*httptest.ResponseRecorder, sharedErrors.ProblemDetails)
	}{
		{
			name: "list_secrets_direct",
			port: &stubSecretsPort{listSecretsErr: context.DeadlineExceeded},
			call: func(h *SecretsHandler) (*httptest.ResponseRecorder, sharedErrors.ProblemDetails) {
				return callStub(t, h.HandleList, http.MethodGet, "/api/v1/secrets", "", nil)
			},
		},
		{
			name: "list_secrets_wrapped",
			port: &stubSecretsPort{listSecretsErr: fmt.Errorf("query failed: %w", context.DeadlineExceeded)},
			call: func(h *SecretsHandler) (*httptest.ResponseRecorder, sharedErrors.ProblemDetails) {
				return callStub(t, h.HandleList, http.MethodGet, "/api/v1/secrets", "", nil)
			},
		},
		{
			name: "list_leases_direct",
			port: &stubSecretsPort{listLeasesErr: context.DeadlineExceeded},
			call: func(h *SecretsHandler) (*httptest.ResponseRecorder, sharedErrors.ProblemDetails) {
				return callStub(t, h.HandleListLeases, http.MethodGet, "/api/v1/secrets/leases", "", nil)
			},
		},
		{
			name: "issue_lease_wrapped",
			port: &stubSecretsPort{issueLeaseErr: fmt.Errorf("tx failed: %w", context.DeadlineExceeded)},
			call: func(h *SecretsHandler) (*httptest.ResponseRecorder, sharedErrors.ProblemDetails) {
				return callStub(t, h.HandleIssueLease, http.MethodPost, "/api/v1/secrets/leases", `{"role":"reader"}`, map[string]string{"Idempotency-Key": "k-1"})
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewSecretsHandler(tc.port, 100)
			rec, prob := tc.call(h)
			if rec.Code != http.StatusGatewayTimeout || prob.Code != "DEADLINE_EXCEEDED" || !prob.Retryable {
				t.Fatalf("want 504 DEADLINE_EXCEEDED retryable=true, got %d %s retryable=%v (%s)", rec.Code, prob.Code, prob.Retryable, rec.Body.String())
			}
		})
	}
	portApp := problem(kernel.NewPortError(kernel.PortErrorUnknown, "post-send timeout", context.DeadlineExceeded))
	if portApp.StatusCode != http.StatusServiceUnavailable || portApp.CanonicalCode != "DEPENDENCY_UNAVAILABLE" {
		t.Fatalf("PortErrorUnknown wrapping DeadlineExceeded must stay 503 DEPENDENCY_UNAVAILABLE, got %+v", portApp)
	}
}
