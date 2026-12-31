/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MONITORING ADAPTER (V.3 role 11, I-04, I-14, I-23, I-147)

 1. Role:
    - Bounded GET or POST to a user-configured source with its bearer token, through the resolver's guarded client only.
 2. Invariants:
    - One executor per tenant and source, so one tenant's broken source never opens another's breaker. POST is never retried.
    - Redirects are not followed. The body is capped at the configured size. A non-JSON body is returned as a JSON string.
    - The token, the address and the query never reach an error, a span or a log.
    - Zero inline comments below this header.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type MonitoringAdapter struct {
	resolver  ports.ConnectionResolver
	opts      VendorOptions
	executors sync.Map
}

func NewMonitoringAdapter(resolver ports.ConnectionResolver, opts VendorOptions) *MonitoringAdapter {
	return &MonitoringAdapter{resolver: resolver, opts: opts}
}

func (a *MonitoringAdapter) executor(tenantID, source string) *resilience.ResilienceExecutor {
	found, _ := a.executors.LoadOrStore(tenantID+"|"+source, newExecutor(a.opts.Resilience, source))
	return found.(*resilience.ResilienceExecutor)
}

func (a *MonitoringAdapter) Call(ctx context.Context, tenantID string, endpoint contracts.SourceEndpoint, request contracts.SourceRequest) (contracts.SourceResponse, error) {
	var out contracts.SourceResponse
	idempotent := request.Method == http.MethodGet
	err := measured(integrationPrefix+endpoint.Source, strings.ToLower(request.Method), func() error {
		return a.executor(tenantID, endpoint.Source).Execute(ctx, idempotent, func(ctx context.Context) error {
			return instrument.ClientSpan(ctx, request.Method+" "+endpoint.Source, func(ctx context.Context) (e error) {
				out, e = a.attempt(ctx, endpoint, request)
				return
			})
		})
	})
	return out, err
}

func (a *MonitoringAdapter) build(ctx context.Context, endpoint contracts.SourceEndpoint, request contracts.SourceRequest) (*http.Request, error) {
	target := strings.TrimRight(endpoint.BaseURL, "/") + request.Path
	if len(request.Query) > 0 {
		target += "?" + request.Query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, request.Method, target, bytes.NewReader(request.Body))
	if err != nil || req.URL.Host == "" {
		return nil, portError(kernel.PortErrorUnavailable, endpoint.Source+" address is not usable", nil)
	}
	if len(request.Body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if endpoint.Token != "" {
		req.Header.Set("Authorization", "Bearer "+endpoint.Token)
	}
	for name, value := range request.Headers {
		req.Header.Set(name, value)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	return req, nil
}

func (a *MonitoringAdapter) attempt(ctx context.Context, endpoint contracts.SourceEndpoint, request contracts.SourceRequest) (contracts.SourceResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, a.opts.Timeout)
	defer cancel()
	req, err := a.build(ctx, endpoint, request)
	if err != nil {
		return contracts.SourceResponse{}, err
	}
	client := *a.resolver.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return contracts.SourceResponse{}, transportFailure(endpoint.Source, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return contracts.SourceResponse{}, sourceStatusFailure(endpoint.Source, resp.StatusCode)
	}
	return a.read(endpoint.Source, resp)
}

func transportFailure(source string, err error) error {
	if isTimeout(err) {
		return portError(kernel.PortErrorUnavailable, source+" request deadline exceeded", context.DeadlineExceeded)
	}
	var appErr *sharedErrors.ApplicationError
	if errors.As(err, &appErr) {
		return appErr
	}
	return portError(kernel.PortErrorUnavailable, source+" request failed", nil)
}

func sourceStatusFailure(source string, status int) error {
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return sharedErrors.NewRuleViolationError(contracts.RuleSourceRejected, contracts.MsgSourceRejected)
	case http.StatusNotFound:
		return sharedErrors.NewNotFoundError(contracts.MsgSourceNotFound)
	case http.StatusConflict:
		return sharedErrors.NewConflictError(contracts.MsgSourceRejected)
	case http.StatusPreconditionFailed:
		return sharedErrors.NewPreconditionFailedError(contracts.MsgResourceStale)
	}
	return portError(statusKind(source, status), source+" answered with an error status", nil)
}

func (a *MonitoringAdapter) read(source string, resp *http.Response) (contracts.SourceResponse, error) {
	raw, err := io.ReadAll(io.LimitReader(resp.Body, a.opts.MaxBytes+1))
	if err != nil {
		return contracts.SourceResponse{}, transportFailure(source, err)
	}
	if int64(len(raw)) > a.opts.MaxBytes {
		return contracts.SourceResponse{}, portError(kernel.PortErrorRejected, source+" response exceeds the size cap", nil)
	}
	if !json.Valid(raw) {
		if raw, err = json.Marshal(string(raw)); err != nil {
			return contracts.SourceResponse{}, portError(kernel.PortErrorUnknown, source+" response is not readable", err)
		}
	}
	return contracts.SourceResponse{ContentType: resp.Header.Get("Content-Type"), Body: raw}, nil
}
