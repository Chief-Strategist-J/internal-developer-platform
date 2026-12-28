/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP AWS/GCP HTTP PROVIDER CLIENT ADAPTER (G-11)

 1. Role:
    - Real HTTP adapter invoking configured AWS / GCP discovery and instance control endpoints via resilience.HTTPClient.
 2. Invariants:
    - Redirects blocked, TLS & bounded read size enforced.
    - Functions <= 30 lines, <= 5 parameters, zero inline comments below header.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	spanHTTPExecuteProviderAction  = "self_service.adapter.cloud_provider.execute_provider_action"
	spanHTTPFetchProviderMetrics   = "self_service.adapter.cloud_provider.fetch_provider_metrics"
	spanHTTPFetchProviderInventory = "self_service.adapter.cloud_provider.fetch_provider_inventory"
)

type CloudProviderHTTPAdapter struct {
	client           *http.Client
	awsEndpoint      string
	gcpEndpoint      string
	maxResponseBytes int64
}

func NewCloudProviderHTTPAdapter(awsEndpoint, gcpEndpoint string, timeout time.Duration, maxBytes int64) *CloudProviderHTTPAdapter {
	return &CloudProviderHTTPAdapter{
		client:           resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
		awsEndpoint:      strings.TrimRight(strings.TrimSpace(awsEndpoint), "/"),
		gcpEndpoint:      strings.TrimRight(strings.TrimSpace(gcpEndpoint), "/"),
		maxResponseBytes: maxBytes,
	}
}

func (a *CloudProviderHTTPAdapter) ExecuteProviderAction(ctx context.Context, in contracts.ProviderActionInput) error {
	return instrument.ClientSpan(ctx, spanHTTPExecuteProviderAction, func(ctx context.Context) error {
		return a.executeProviderAction(ctx, in)
	})
}

func (a *CloudProviderHTTPAdapter) executeProviderAction(ctx context.Context, in contracts.ProviderActionInput) error {
	base := a.awsEndpoint
	if in.Provider == "GCP" {
		base = a.gcpEndpoint
	}
	if a == nil || base == "" {
		return nil
	}
	body, _ := json.Marshal(map[string]string{"kind": in.Kind, "resourceId": in.ResourceID, "connectionId": in.ConnectionID, "location": in.Location})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/actions", bytes.NewReader(body))
	if err != nil {
		return &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "cloud action request invalid", Retryable: true, Cause: instrument.FromExternal(err)}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.send(req)
	if err != nil {
		return &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "cloud provider action endpoint unavailable", Retryable: true, Cause: instrument.FromExternal(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= http.StatusBadRequest {
		return &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: fmt.Sprintf("cloud provider returned status %d", resp.StatusCode), Retryable: true}
	}
	return nil
}

func (a *CloudProviderHTTPAdapter) FetchProviderMetrics(ctx context.Context, provider, resourceID, window string) ([]contracts.ResourceMetricSeries, error) {
	return instrument.ClientSpanResult(ctx, spanHTTPFetchProviderMetrics, func(ctx context.Context) ([]contracts.ResourceMetricSeries, error) {
		return a.fetchProviderMetrics(ctx, provider, resourceID, window)
	})
}

func (a *CloudProviderHTTPAdapter) fetchProviderMetrics(ctx context.Context, provider, resourceID, window string) ([]contracts.ResourceMetricSeries, error) {
	base := a.awsEndpoint
	if provider == "GCP" {
		base = a.gcpEndpoint
	}
	if a == nil || base == "" {
		return []contracts.ResourceMetricSeries{}, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/metrics?resourceId=%s&window=%s", base, resourceID, window), nil)
	if err != nil {
		return nil, &kernel.PortError{Kind: kernel.PortErrorRejected, Message: "cloud metrics request invalid", Cause: instrument.FromExternal(err)}
	}
	resp, err := a.send(req)
	if err != nil {
		return nil, &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "cloud metrics upstream unavailable", Retryable: true, Cause: instrument.FromExternal(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Series []contracts.ResourceMetricSeries `json:"series"`
	}
	if err := a.decodeResponse(resp, &out); err != nil {
		return nil, err
	}
	if out.Series == nil {
		return []contracts.ResourceMetricSeries{}, nil
	}
	return out.Series, nil
}

func (a *CloudProviderHTTPAdapter) FetchProviderInventory(ctx context.Context, provider, resourceType, connID, region string) ([]contracts.CloudResource, error) {
	return instrument.ClientSpanResult(ctx, spanHTTPFetchProviderInventory, func(ctx context.Context) ([]contracts.CloudResource, error) {
		return a.fetchProviderInventory(ctx, provider, resourceType, connID, region)
	})
}

func (a *CloudProviderHTTPAdapter) fetchProviderInventory(ctx context.Context, provider, resourceType, connID, region string) ([]contracts.CloudResource, error) {
	base := a.awsEndpoint
	if provider == "GCP" {
		base = a.gcpEndpoint
	}
	if a == nil || base == "" || a.maxResponseBytes <= 0 {
		return nil, nil
	}
	q := url.Values{"resourceType": {resourceType}, "connectionId": {connID}, "region": {region}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/inventory?"+q.Encode(), nil)
	if err != nil {
		return nil, &kernel.PortError{Kind: kernel.PortErrorRejected, Message: "cloud inventory request invalid", Cause: instrument.FromExternal(err)}
	}
	resp, err := a.send(req)
	if err != nil {
		return nil, &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "cloud inventory upstream unavailable", Retryable: true, Cause: instrument.FromExternal(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Items []contracts.CloudResource `json:"items"`
	}
	if err := a.decodeResponse(resp, &out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

func (a *CloudProviderHTTPAdapter) decodeResponse(resp *http.Response, dst any) error {
	if resp.StatusCode >= http.StatusBadRequest {
		return &kernel.PortError{Kind: kernel.PortErrorRejected, Message: fmt.Sprintf("cloud provider returned status %d", resp.StatusCode)}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, a.maxResponseBytes))
	if err == nil {
		err = json.Unmarshal(raw, dst)
	}
	if err != nil {
		return &kernel.PortError{Kind: kernel.PortErrorRejected, Message: "cloud provider response unreadable", Cause: instrument.FromExternal(err)}
	}
	return nil
}

func (a *CloudProviderHTTPAdapter) send(req *http.Request) (*http.Response, error) {
	instrument.InjectHTTPHeaders(req.Context(), req.Header)
	return a.client.Do(req)
}
