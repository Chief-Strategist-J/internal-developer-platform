/*
Package adapters provides HTTP client integration for local sidecar Policy Decision Points (OPA / Cedar).
It translates RBAC evaluation requests into sidecar HTTP payloads and enforces strict timeouts.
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

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	spanSidecarEvaluate = "http.rbac.sidecar.evaluate"
	spanSidecarHealth   = "http.rbac.sidecar.health_check"
)

type HTTPSidecarPDPAdapter struct {
	config     rbacContracts.SidecarPDPConfig
	httpClient *http.Client
}

func NewHTTPSidecarPDPAdapter(cfg rbacContracts.SidecarPDPConfig) *HTTPSidecarPDPAdapter {
	timeout := time.Duration(cfg.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 250 * time.Millisecond
	}
	return &HTTPSidecarPDPAdapter{
		config: cfg,
		httpClient: resilience.NewHTTPClient(resilience.HTTPClientConfig{
			Timeout:        timeout,
			BlockRedirects: true,
		}),
	}
}

type opaInputWrapper struct {
	Input rbacContracts.SidecarDecisionRequest `json:"input"`
}

type opaResponse struct {
	Result bool `json:"result"`
}

type cedarResponse struct {
	Decision string `json:"decision"`
}

func (a *HTTPSidecarPDPAdapter) EvaluateSidecar(ctx context.Context, req rbacContracts.SidecarDecisionRequest) (rbacContracts.SidecarDecisionResult, error) {
	return instrument.ClientSpanResult(ctx, spanSidecarEvaluate, func(ctx context.Context) (rbacContracts.SidecarDecisionResult, error) {
		return a.postSidecarDecision(ctx, req)
	})
}

func (a *HTTPSidecarPDPAdapter) postSidecarDecision(ctx context.Context, req rbacContracts.SidecarDecisionRequest) (rbacContracts.SidecarDecisionResult, error) {
	body, err := a.marshalSidecarBody(req)
	if err != nil {
		return rbacContracts.SidecarDecisionResult{}, instrument.FromExternal(err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.sidecarURL(), bytes.NewReader(body))
	if err != nil {
		return rbacContracts.SidecarDecisionResult{}, instrument.FromExternal(err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	instrument.InjectHTTPHeaders(ctx, httpReq.Header)
	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return rbacContracts.SidecarDecisionResult{}, instrument.FromExternal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return rbacContracts.SidecarDecisionResult{}, instrument.NewError("rbac.sidecar_status", fmt.Sprintf("sidecar PDP returned status %d", resp.StatusCode))
	}
	return a.decodeSidecarResponse(resp)
}

func (a *HTTPSidecarPDPAdapter) sidecarURL() string {
	base := strings.TrimRight(a.config.Endpoint, "/")
	path := strings.TrimLeft(a.config.PolicyPath, "/")
	if path == "" {
		if a.config.Engine == rbacContracts.SidecarEngineCedar {
			path = "v1/is_authorized"
		} else {
			path = "v1/data/rbac/allow"
		}
	}
	return base + "/" + path
}

func (a *HTTPSidecarPDPAdapter) marshalSidecarBody(req rbacContracts.SidecarDecisionRequest) ([]byte, error) {
	if a.config.Engine == rbacContracts.SidecarEngineCedar {
		return json.Marshal(req)
	}
	return json.Marshal(opaInputWrapper{Input: req})
}

func (a *HTTPSidecarPDPAdapter) decodeSidecarResponse(resp *http.Response) (rbacContracts.SidecarDecisionResult, error) {
	if a.config.Engine == rbacContracts.SidecarEngineCedar {
		var cr cedarResponse
		if err := json.NewDecoder(resp.Body).Decode(&cr); err != nil {
			return rbacContracts.SidecarDecisionResult{}, instrument.FromExternal(err)
		}
		return rbacContracts.SidecarDecisionResult{
			Allowed: strings.EqualFold(cr.Decision, "Allow"),
			Engine:  rbacContracts.SidecarEngineCedar,
			Reason:  "cedar sidecar decision: " + cr.Decision,
		}, nil
	}
	var or opaResponse
	if err := json.NewDecoder(resp.Body).Decode(&or); err != nil {
		return rbacContracts.SidecarDecisionResult{}, instrument.FromExternal(err)
	}
	reason := "opa sidecar denied"
	if or.Result {
		reason = "opa sidecar allowed"
	}
	return rbacContracts.SidecarDecisionResult{
		Allowed: or.Result,
		Engine:  rbacContracts.SidecarEngineOPA,
		Reason:  reason,
	}, nil
}

func (a *HTTPSidecarPDPAdapter) HealthCheck(ctx context.Context) error {
	return instrument.ClientSpan(ctx, spanSidecarHealth, a.getSidecarHealth)
}

func (a *HTTPSidecarPDPAdapter) getSidecarHealth(ctx context.Context) error {
	base := strings.TrimRight(a.config.Endpoint, "/")
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil)
	if err != nil {
		return instrument.FromExternal(err)
	}
	instrument.InjectHTTPHeaders(ctx, httpReq.Header)
	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return instrument.FromExternal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return instrument.NewError("rbac.sidecar_status", fmt.Sprintf("sidecar PDP health check failed with status %d", resp.StatusCode))
	}
	return nil
}
