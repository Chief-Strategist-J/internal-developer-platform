/*
ALGORITHM & ARCHITECTURE BLUEPRINT: WORKLOAD API HTTP HANDOFF ADAPTER (ADR-001, T-1, P0-02)

 1. Role:
    - Implements ports.WorkloadHandoffPort by submitting declarative WorkloadSpec payloads
    to POST /api/v1/workloads with the deterministic Idempotency-Key.
 2. Invariants:
    - Never bypasses admission or writes Kubernetes/cloud resources directly.
    - Uses resilience.NewHTTPClient exclusively (I-146); fails closed when BaseURL is unset.
    - Zero comments below package declaration; <= 30 lines and <= 5 params per function.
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

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type WorkloadAPIConfig struct {
	BaseURL        string
	BearerToken    string
	RequestTimeout time.Duration
	AllowedHosts   []string
	Resilience     resilience.ResilienceConfig
}

type HTTPWorkloadHandoffAdapter struct {
	cfg      WorkloadAPIConfig
	client   *http.Client
	executor *resilience.ResilienceExecutor
}

var _ ports.WorkloadHandoffPort = (*HTTPWorkloadHandoffAdapter)(nil)

func NewHTTPWorkloadHandoffAdapter(cfg WorkloadAPIConfig) *HTTPWorkloadHandoffAdapter {
	return &HTTPWorkloadHandoffAdapter{
		cfg:      cfg,
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.RequestTimeout, BlockRedirects: true}),
		executor: newAdapterExecutor("service-templates-workload", cfg.Resilience),
	}
}

type workloadSubmitPayload struct {
	ID             string `json:"id"`
	TenantID       string `json:"tenantId"`
	ServiceID      string `json:"serviceId"`
	Namespace      string `json:"namespace"`
	WorkloadName   string `json:"workloadName"`
	Image          string `json:"image"`
	Replicas       int    `json:"replicas"`
	CPURequest     string `json:"cpuRequest"`
	CPULimit       string `json:"cpuLimit"`
	MemoryRequest  string `json:"memoryRequest"`
	MemoryLimit    string `json:"memoryLimit"`
	IdempotencyKey string `json:"idempotencyKey"`
	CostCenter     string `json:"costCenter"`
	IncidentTier   string `json:"incidentTier"`
	OnCallPager    string `json:"onCallPager,omitempty"`
	RunbookURL     string `json:"runbookUrl,omitempty"`
}

func (a *HTTPWorkloadHandoffAdapter) SubmitWorkload(ctx context.Context, spec contracts.WorkloadHandoffSpec) (ports.WorkloadHandoffResult, error) {
	return instrument.ClientSpanResult(ctx, "workload.service_templates.submit_handoff", func(c context.Context) (ports.WorkloadHandoffResult, error) {
		if strings.TrimSpace(a.cfg.BaseURL) == "" {
			return ports.WorkloadHandoffResult{}, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "Workload API base URL is not configured", Retryable: true})
		}
		if err := validateAdapterURL(a.cfg.BaseURL, a.cfg.AllowedHosts); err != nil {
			return ports.WorkloadHandoffResult{}, err
		}
		raw, err := json.Marshal(toWorkloadSubmitPayload(spec))
		if err != nil {
			return ports.WorkloadHandoffResult{}, instrument.FromExternal(err)
		}
		var out ports.WorkloadHandoffResult
		execErr := a.executor.Execute(c, false, func(execCtx context.Context) error {
			res, sErr := a.doSubmit(execCtx, spec, raw)
			out = res
			return sErr
		})
		return out, execErr
	}, attribute.String("tenant.id", spec.TenantID), attribute.String("workload.name", spec.WorkloadName))
}

func toWorkloadSubmitPayload(spec contracts.WorkloadHandoffSpec) workloadSubmitPayload {
	return workloadSubmitPayload{
		ID: spec.ID, TenantID: spec.TenantID, ServiceID: spec.ServiceID,
		Namespace: spec.Namespace, WorkloadName: spec.WorkloadName, Image: spec.Image,
		Replicas: spec.Replicas, CPURequest: spec.CPURequest, CPULimit: spec.CPULimit,
		MemoryRequest: spec.MemoryRequest, MemoryLimit: spec.MemoryLimit,
		IdempotencyKey: spec.IdempotencyKey, CostCenter: spec.CostCenter,
		IncidentTier: spec.IncidentTier, OnCallPager: spec.OnCallPager, RunbookURL: spec.RunbookURL,
	}
}

func (a *HTTPWorkloadHandoffAdapter) doSubmit(ctx context.Context, spec contracts.WorkloadHandoffSpec, raw []byte) (ports.WorkloadHandoffResult, error) {
	url := strings.TrimRight(a.cfg.BaseURL, "/") + "/api/v1/workloads"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return ports.WorkloadHandoffResult{}, instrument.FromExternal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", spec.IdempotencyKey)
	req.Header.Set("x-tenant-id", spec.TenantID)
	if a.cfg.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.cfg.BearerToken)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, err := a.client.Do(req)
	if err != nil {
		instrument.Log(ctx, observability.LogLevelError, "workload api handoff http request failed", observability.String("service", spec.ServiceID))
		return ports.WorkloadHandoffResult{}, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "Workload API handoff failed", Cause: err, Retryable: true})
	}
	defer resp.Body.Close()
	return parseWorkloadSubmitResponse(resp)
}

type workloadSubmitEnvelope struct {
	ID                string `json:"id"`
	WorkloadRequestID string `json:"workloadRequestId"`
	Provision         struct {
		ID string `json:"id"`
	} `json:"provision"`
	Data struct {
		ID                string `json:"id"`
		WorkloadRequestID string `json:"workloadRequestId"`
		Provision         struct {
			ID string `json:"id"`
		} `json:"provision"`
	} `json:"data"`
}

func extractWorkloadRequestID(body workloadSubmitEnvelope) string {
	for _, candidate := range []string{
		body.Data.WorkloadRequestID,
		body.Data.Provision.ID,
		body.Data.ID,
		body.WorkloadRequestID,
		body.Provision.ID,
		body.ID,
	} {
		if strings.TrimSpace(candidate) != "" {
			return strings.TrimSpace(candidate)
		}
	}
	return ""
}

func parseWorkloadSubmitResponse(resp *http.Response) (ports.WorkloadHandoffResult, error) {
	if resp.StatusCode == http.StatusUnprocessableEntity || resp.StatusCode == http.StatusForbidden {
		return ports.WorkloadHandoffResult{Accepted: false}, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorRejected, Message: fmt.Sprintf("Workload API rejected handoff HTTP %d", resp.StatusCode)})
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ports.WorkloadHandoffResult{}, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: fmt.Sprintf("Workload API HTTP %d", resp.StatusCode), Retryable: resp.StatusCode >= 500})
	}
	var payload workloadSubmitEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ports.WorkloadHandoffResult{}, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "Workload API returned invalid JSON", Cause: err})
	}
	requestID := extractWorkloadRequestID(payload)
	if requestID == "" {
		return ports.WorkloadHandoffResult{}, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "Workload API response missing workload request id"})
	}
	return ports.WorkloadHandoffResult{WorkloadRequestID: requestID, Accepted: true}, nil
}
