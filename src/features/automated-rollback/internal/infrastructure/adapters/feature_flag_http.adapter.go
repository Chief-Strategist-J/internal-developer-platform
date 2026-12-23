/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HTTP FEATURE FLAG ADAPTER (V.3 role 11, D-RB-FLAGS, OB v4.0)

1. Purpose:
   - Implements ports.FeatureFlagPort by POSTing the flags to disable to the configured provider endpoint.
2. Invariants:
   - Endpoint, token and timeout come from config; redirects are blocked; the response body is bounded.
   - Zero inline comments below this header.
*/

package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

type HTTPFeatureFlagAdapter struct {
	endpoint string
	token    string
	client   *http.Client
	executor *resilience.ResilienceExecutor
}

func NewHTTPFeatureFlagAdapter(endpoint, token string, timeout time.Duration) *HTTPFeatureFlagAdapter {
	return &HTTPFeatureFlagAdapter{
		endpoint: strings.TrimSpace(endpoint),
		token:    token,
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
		executor: newAdapterExecutor("automated-rollback-feature-flags"),
	}
}

type disableFlagsRequest struct {
	TenantID    string   `json:"tenantId"`
	ServiceName string   `json:"serviceName"`
	Flags       []string `json:"flags"`
}

func (a *HTTPFeatureFlagAdapter) DisableFlags(ctx context.Context, tenantID, serviceName string, flags []string) error {
	start := time.Now()
	err := instrument.ClientSpan(ctx, "POST feature_flag_provider disable_flags", func(cctx context.Context) error {
		if uErr := validateOutboundURL(a.endpoint); uErr != nil {
			return uErr
		}
		payload, mErr := json.Marshal(disableFlagsRequest{TenantID: tenantID, ServiceName: serviceName, Flags: flags})
		if mErr != nil {
			return instrument.FromExternal(mErr)
		}
		return a.executor.Execute(cctx, false, func(execCtx context.Context) error {
			return a.sendDisableFlags(execCtx, payload)
		})
	})
	return recordCPMetric("automated-rollback-feature-flags", "disable_flags", start, err)
}

func (a *HTTPFeatureFlagAdapter) sendDisableFlags(ctx context.Context, payload []byte) error {
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint, bytes.NewReader(payload))
	if reqErr != nil {
		return instrument.FromExternal(reqErr)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	req.Header.Set("Authorization", "Bearer "+a.token)
	req.Header.Set("Content-Type", "application/json")
	resp, doErr := a.client.Do(req)
	if doErr != nil {
		return instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("feature flag provider request failed"))
	}
	defer func() { _ = resp.Body.Close() }()
	if kind := gitProviderErrorKind(resp.StatusCode); kind != "" {
		return instrument.NewError(kind, fmt.Sprintf("feature flag provider returned status %d", resp.StatusCode))
	}
	return nil
}
