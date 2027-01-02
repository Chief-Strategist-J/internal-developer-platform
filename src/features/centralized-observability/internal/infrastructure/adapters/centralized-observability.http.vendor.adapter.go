/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY VENDOR HTTP (V.3 role 11, I-13, I-42, I-145, I-146, I-147)

 1. Role:
    - Bounded GET shared by the Loki and Tempo adapters and the mapping of every vendor outcome to one kernel.PortError kind.
 2. Invariants:
    - The deadline is the caller deadline, shortened to the configured request timeout; the service layer never retries.
    - Redirects are never followed: a 3xx answer is rejected. The body is read up to the configured cap plus one byte; more is rejected.
    - 400 on our own generated query is internal, 401 and 403 are credential, 404 is vendor specific, 429 is throttled with Retry-After,
    5xx and transport failures are unavailable. The vendor body never reaches the caller.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

const integrationPrefix = "centralized-observability-"

type VendorOptions struct {
	Timeout    time.Duration
	MaxBytes   int64
	Resilience resilience.ResilienceConfig
	Tenant     func(ctx context.Context, tenantID, vendor string) (string, error)
	Guarded    *http.Client
}

type vendorClient struct {
	name     string
	client   *http.Client
	opts     VendorOptions
	executor *resilience.ResilienceExecutor
}

func newExecutor(base resilience.ResilienceConfig, vendor string) *resilience.ResilienceExecutor {
	if base.MaxRetries == 0 && base.FailureThreshold == 0 {
		base = resilience.DefaultResilienceConfig()
	}
	id := integrationPrefix + vendor
	base.IntegrationID, base.KillSwitchKey, base.Provider = id, id, id
	return resilience.NewResilienceExecutor(base)
}

func newVendorClient(name string, client *http.Client, opts VendorOptions) vendorClient {
	own := *client
	own.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return vendorClient{name: name, client: &own, opts: opts, executor: newExecutor(opts.Resilience, name)}
}

func measured(integrationID, operation string, call func() error) error {
	start := time.Now()
	err := call()
	outcome, kind := "success", ""
	if err != nil {
		outcome, kind = "error", errorKind(err)
	}
	observability.RecordIntegrationCall(integrationID, operation, outcome, kind, time.Since(start))
	return err
}

func errorKind(err error) string {
	var port *kernel.PortError
	if errors.As(err, &port) {
		return string(port.Kind)
	}
	appErr, ok := sharedErrors.AsApplicationError(err)
	switch {
	case ok && appErr.StatusCode == http.StatusTooManyRequests:
		return string(kernel.PortErrorThrottled)
	case ok && appErr.StatusCode < http.StatusInternalServerError:
		return string(kernel.PortErrorRejected)
	}
	return string(kernel.PortErrorUnavailable)
}

func portError(kind kernel.PortErrorKind, message string, cause error) error {
	return instrument.NewError(string(kind), message, kernel.NewPortError(kind, message, cause))
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
}

func statusKind(vendor string, status int) kernel.PortErrorKind {
	switch {
	case status == http.StatusBadRequest:
		return kernel.PortErrorInternal
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return kernel.PortErrorCredential
	case status == http.StatusNotFound && vendor == vendorTempo:
		return kernel.PortErrorNotFound
	case status == http.StatusNotFound:
		return kernel.PortErrorInternal
	case status == http.StatusConflict:
		return kernel.PortErrorConflict
	case status == http.StatusTooManyRequests:
		return kernel.PortErrorThrottled
	case status == http.StatusRequestTimeout || status >= http.StatusInternalServerError:
		return kernel.PortErrorUnavailable
	}
	return kernel.PortErrorRejected
}

func retryAfter(resp *http.Response) time.Duration {
	seconds, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if err != nil || seconds <= 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

func (v vendorClient) failure(err error) error {
	if isTimeout(err) {
		return portError(kernel.PortErrorUnavailable, v.name+" request deadline exceeded", errors.Join(context.DeadlineExceeded, err))
	}
	return portError(kernel.PortErrorUnavailable, v.name+" request failed", err)
}

func (v vendorClient) statusFailure(resp *http.Response) error {
	kind := statusKind(v.name, resp.StatusCode)
	err := portError(kind, fmt.Sprintf("%s answered %d", v.name, resp.StatusCode), nil)
	var port *kernel.PortError
	if errors.As(err, &port) {
		port.RetryAfter = retryAfter(resp)
	}
	return err
}

func (v vendorClient) read(resp *http.Response) ([]byte, error) {
	if resp.StatusCode != http.StatusOK {
		return nil, v.statusFailure(resp)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, v.opts.MaxBytes+1))
	if err != nil {
		return nil, v.failure(err)
	}
	if int64(len(body)) > v.opts.MaxBytes {
		return nil, portError(kernel.PortErrorRejected, v.name+" response exceeds the size cap", nil)
	}
	return body, nil
}

func (v vendorClient) get(ctx context.Context, tenantID, operation, platform, path string) ([]byte, error) {
	v, base, err := v.endpoint(ctx, tenantID, platform)
	if err != nil {
		return nil, err
	}
	target := base + path
	var body []byte
	err = measured(integrationPrefix+v.name, operation, func() error {
		return v.executor.Execute(ctx, true, func(ctx context.Context) error {
			return instrument.ClientSpan(ctx, "GET "+v.name+" "+operation, func(ctx context.Context) (e error) {
				body, e = v.attempt(ctx, target)
				return
			})
		})
	})
	if err != nil {
		return nil, err
	}
	return body, nil
}

func (v vendorClient) attempt(ctx context.Context, target string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, v.opts.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil || req.URL.Host == "" {
		return nil, portError(kernel.PortErrorUnavailable, v.name+" is not configured", err)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, err := v.client.Do(req)
	if err != nil {
		return nil, v.failure(err)
	}
	defer func() { _ = resp.Body.Close() }()
	return v.read(resp)
}
