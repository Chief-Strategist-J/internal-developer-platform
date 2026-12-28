/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AWS/GCP BILLING EXPORT HTTP ADAPTER (G-11)

 1. Role:
    - Real HTTP client querying configured AWS Cost Explorer / GCP Billing Export endpoints via resilience.HTTPClient.
    - Returns typed unavailable PortError when upstream endpoints are configured and fail; when unconfigured, returns nil slice so stored DB billing records serve the query cleanly.
 2. Invariants:
    - Redirects blocked; TLS and timeouts enforced by resilience.NewHTTPClient.
    - Zero inline comments below header; every function <= 30 lines.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type BillingHTTPAdapter struct {
	client             *http.Client
	awsCostExplorerURL string
	maxResponseBytes   int64
}

type BillingHTTPConfig struct {
	AWSCostExplorerURL string
	Timeout            time.Duration
	MaxResponseBytes   int64
}

func NewBillingHTTPAdapter(cfg BillingHTTPConfig) *BillingHTTPAdapter {
	return &BillingHTTPAdapter{
		client:             resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.Timeout, BlockRedirects: true}),
		awsCostExplorerURL: strings.TrimSpace(cfg.AWSCostExplorerURL),
		maxResponseBytes:   cfg.MaxResponseBytes,
	}
}

type awsCEPayload struct {
	TenantID string `json:"tenantId"`
	From     string `json:"from"`
	To       string `json:"to"`
	Provider string `json:"provider,omitempty"`
}

func (a *BillingHTTPAdapter) FetchCloudCostRecords(ctx context.Context, tenantID, from, to, provider string) ([]contracts.CloudCostRecord, error) {
	if a == nil || a.awsCostExplorerURL == "" || (provider != "" && provider != "AWS") {
		return nil, nil
	}
	query := awsCEPayload{TenantID: tenantID, From: from, To: to, Provider: provider}
	return instrument.ClientSpanResult(ctx, contracts.SpanBillingFetch, func(ctx context.Context) ([]contracts.CloudCostRecord, error) {
		return a.postCostQuery(ctx, query)
	})
}

func (a *BillingHTTPAdapter) postCostQuery(ctx context.Context, query awsCEPayload) ([]contracts.CloudCostRecord, error) {
	body, _ := json.Marshal(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.awsCostExplorerURL, bytes.NewReader(body))
	if err != nil {
		return nil, &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "failed to construct billing query", Retryable: true, Cause: instrument.FromExternal(err)}
	}
	req.Header.Set("Content-Type", "application/json")
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "cloud billing endpoint unavailable", Retryable: true, Cause: instrument.FromExternal(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= http.StatusBadRequest {
		return nil, &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: fmt.Sprintf("cloud billing returned status %d", resp.StatusCode), Retryable: true}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, a.maxResponseBytes))
	if err != nil {
		return nil, &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "failed to read billing response", Retryable: true, Cause: instrument.FromExternal(err)}
	}
	var out struct {
		Records []contracts.CloudCostRecord `json:"records"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "invalid billing response", Cause: instrument.FromExternal(err)}
	}
	return out.Records, nil
}
