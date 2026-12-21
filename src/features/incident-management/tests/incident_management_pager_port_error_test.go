/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT PAGER PORT ERROR TESTS (H-30, H-31, T1, T3)

 1. Role:
    - Verifies HTTPPager maps HTTP statuses, pre-send transport failures, and post-send timeouts to kernel.PortError kinds.
 2. Invariants:
    - Routing keys and response bodies never leak into returned errors.
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/shared/kernel"
)

type imtFakeTransport struct {
	fn func(*http.Request) (*http.Response, error)
}

func (f imtFakeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f.fn(r)
}

type imtTimeoutErr struct{}

func (imtTimeoutErr) Error() string   { return "i/o timeout" }
func (imtTimeoutErr) Timeout() bool   { return true }
func (imtTimeoutErr) Temporary() bool { return true }

func imtResponse(status int, body string, headers map[string]string) *http.Response {
	h := http.Header{}
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: h}
}

func imtRequirePortError(t *testing.T, err error, wantKind kernel.PortErrorKind, wantRetryable bool, secrets ...string) *kernel.PortError {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error of kind %s, got nil", wantKind)
	}
	var port *kernel.PortError
	if !errors.As(err, &port) {
		t.Fatalf("expected *kernel.PortError, got %T (%v)", err, err)
	}
	if port.Kind != wantKind {
		t.Fatalf("kind = %s, want %s (err=%v)", port.Kind, wantKind, err)
	}
	if port.Retryable != wantRetryable {
		t.Fatalf("kind %s retryable = %v, want %v", port.Kind, port.Retryable, wantRetryable)
	}
	for _, secret := range secrets {
		if secret != "" && strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaked %q: %v", secret, err)
		}
	}
	return port
}

func TestH31_HTTPPagerStatusMappings(t *testing.T) {
	cases := []struct {
		name          string
		status        int
		headers       map[string]string
		wantKind      kernel.PortErrorKind
		wantRetryable bool
		wantAfter     time.Duration
	}{
		{"400 invalid", http.StatusBadRequest, nil, kernel.PortErrorInvalid, false, 0},
		{"401 credential", http.StatusUnauthorized, nil, kernel.PortErrorCredential, false, 0},
		{"403 credential", http.StatusForbidden, nil, kernel.PortErrorCredential, false, 0},
		{"404 not_found", http.StatusNotFound, nil, kernel.PortErrorNotFound, false, 0},
		{"409 conflict", http.StatusConflict, nil, kernel.PortErrorConflict, false, 0},
		{"422 rejected", http.StatusUnprocessableEntity, nil, kernel.PortErrorRejected, false, 0},
		{"429 throttled no header", http.StatusTooManyRequests, nil, kernel.PortErrorThrottled, true, 0},
		{"429 throttled seconds", http.StatusTooManyRequests, map[string]string{"Retry-After": "42"}, kernel.PortErrorThrottled, true, 42 * time.Second},
		{"500 unavailable", http.StatusInternalServerError, nil, kernel.PortErrorUnavailable, true, 0},
		{"502 unavailable", http.StatusBadGateway, nil, kernel.PortErrorUnavailable, true, 0},
		{"503 unavailable", http.StatusServiceUnavailable, nil, kernel.PortErrorUnavailable, true, 0},
	}
	page := contracts.Page{DedupKey: "dk-1", IncidentID: "inc-1", Severity: contracts.Sev1, Summary: "db down"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const secretBody = "secret-provider-body-leak"
			tr := imtFakeTransport{fn: func(*http.Request) (*http.Response, error) {
				return imtResponse(tc.status, secretBody, tc.headers), nil
			}}
			pager := adapters.NewHTTPPager(contracts.Config{}.WithDefaults(), tr)
			err := pager.Page(context.Background(), contracts.Target{Provider: contracts.ProviderOpsgenie, Key: "genie-secret-key"}, page)
			port := imtRequirePortError(t, err, tc.wantKind, tc.wantRetryable, "genie-secret-key", secretBody)
			if port.RetryAfter != tc.wantAfter {
				t.Fatalf("RetryAfter = %s, want %s", port.RetryAfter, tc.wantAfter)
			}
		})
	}
}

func TestH31_HTTPPagerThrottledHTTPDateRetryAfter(t *testing.T) {
	future := time.Now().UTC().Add(20 * time.Second).Format(http.TimeFormat)
	tr := imtFakeTransport{fn: func(*http.Request) (*http.Response, error) {
		return imtResponse(http.StatusTooManyRequests, "rate limit", map[string]string{"Retry-After": future}), nil
	}}
	pager := adapters.NewHTTPPager(contracts.Config{}.WithDefaults(), tr)
	err := pager.Page(context.Background(), contracts.Target{Provider: contracts.ProviderPagerDuty, Key: "pd-secret-key"}, contracts.Page{DedupKey: "dk-2"})
	port := imtRequirePortError(t, err, kernel.PortErrorThrottled, true, "pd-secret-key", "rate limit")
	if port.RetryAfter <= 0 || port.RetryAfter > 25*time.Second {
		t.Fatalf("expected positive RetryAfter <= 25s, got %s", port.RetryAfter)
	}
}

func TestH31_HTTPPagerTransportAndTimeoutMappings(t *testing.T) {
	page := contracts.Page{DedupKey: "dk-3", Severity: contracts.Sev1, Summary: "outage"}
	t.Run("pre-send canceled context is unavailable", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		pager := adapters.NewHTTPPager(contracts.Config{}.WithDefaults(), imtFakeTransport{fn: func(*http.Request) (*http.Response, error) {
			t.Fatal("transport should not be invoked on canceled context")
			return nil, nil
		}})
		err := pager.Page(ctx, contracts.Target{Provider: contracts.ProviderPagerDuty, Key: "rk-1"}, page)
		imtRequirePortError(t, err, kernel.PortErrorUnavailable, true, "rk-1")
	})
	t.Run("pre-send dial timeout is unavailable", func(t *testing.T) {
		tr := imtFakeTransport{fn: func(*http.Request) (*http.Response, error) {
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: context.DeadlineExceeded}
		}}
		pager := adapters.NewHTTPPager(contracts.Config{}.WithDefaults(), tr)
		err := pager.Page(context.Background(), contracts.Target{Provider: contracts.ProviderPagerDuty, Key: "rk-2"}, page)
		imtRequirePortError(t, err, kernel.PortErrorUnavailable, true, "rk-2")
	})
	t.Run("pre-send redirect blocked is unavailable", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://evil.example/steal", http.StatusFound)
		}))
		defer srv.Close()
		cfg := contracts.Config{PagerDutyURL: srv.URL}.WithDefaults()
		pager := adapters.NewHTTPPager(cfg, nil)
		err := pager.Page(context.Background(), contracts.Target{Provider: contracts.ProviderPagerDuty, Key: "rk-3"}, page)
		imtRequirePortError(t, err, kernel.PortErrorUnavailable, true, "rk-3")
	})
	t.Run("post-send deadline exceeded is unknown", func(t *testing.T) {
		tr := imtFakeTransport{fn: func(*http.Request) (*http.Response, error) {
			return nil, context.DeadlineExceeded
		}}
		pager := adapters.NewHTTPPager(contracts.Config{}.WithDefaults(), tr)
		err := pager.Page(context.Background(), contracts.Target{Provider: contracts.ProviderOpsgenie, Key: "gk-1"}, page)
		imtRequirePortError(t, err, kernel.PortErrorUnknown, true, "gk-1")
	})
	t.Run("post-send net timeout is unknown", func(t *testing.T) {
		tr := imtFakeTransport{fn: func(*http.Request) (*http.Response, error) {
			return nil, imtTimeoutErr{}
		}}
		pager := adapters.NewHTTPPager(contracts.Config{}.WithDefaults(), tr)
		err := pager.Page(context.Background(), contracts.Target{Provider: contracts.ProviderOpsgenie, Key: "gk-2"}, page)
		imtRequirePortError(t, err, kernel.PortErrorUnknown, true, "gk-2")
	})
	t.Run("post-send real server timeout is unknown", func(t *testing.T) {
		unblock := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-unblock:
			case <-r.Context().Done():
			}
		}))
		defer srv.Close()
		defer close(unblock)
		cfg := contracts.Config{PagerDutyURL: srv.URL, PagerTimeout: 25 * time.Millisecond}.WithDefaults()
		pager := adapters.NewHTTPPager(cfg, nil)
		err := pager.Page(context.Background(), contracts.Target{Provider: contracts.ProviderPagerDuty, Key: "rk-timeout"}, page)
		imtRequirePortError(t, err, kernel.PortErrorUnknown, true, "rk-timeout")
	})
}

func TestH30_ContractsErrorTypeRecognizesPortError(t *testing.T) {
	if got := contracts.ErrorType(kernel.NewPortError(kernel.PortErrorCredential, "bad key", nil)); got != string(kernel.PortErrorCredential) {
		t.Fatalf("got %q, want %q", got, kernel.PortErrorCredential)
	}
	if got := contracts.ErrorType(kernel.NewPortError(kernel.PortErrorInvalid, "bad req", nil)); got != "validation" {
		t.Fatalf("got %q, want validation", got)
	}
}
