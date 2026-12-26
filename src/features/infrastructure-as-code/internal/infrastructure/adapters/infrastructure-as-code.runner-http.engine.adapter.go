/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE RUNNER HTTP ENGINE ADAPTER (V.3 role 11, R-01, I-146)

1. Purpose:
   - REAL EnginePort adapter that delegates plan, apply, verify and drift to the dedicated ephemeral runner service (D-IAC-RUNNER).
     The runner holds the cloud identity and normalizes the engine plan JSON into contracts.PlanDoc; this adapter never touches credentials.
2. Invariants:
   - Every call carries the deterministic Idempotency-Key and the run id; the timeout derives from the caller deadline and config.
   - The shared resilience executor provides breaker and bulkhead; apply is never retried (EC-C03); read paths are.
   - Transport and 5xx failures map to a typed unavailable PortError; upstream bodies are never echoed.
   - Zero inline comments below this header.
*/

package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	runnerPathPlan   = "/v1/plans"
	runnerPathApply  = "/v1/applies"
	runnerPathVerify = "/v1/verifications"
	runnerPathDrift  = "/v1/drift-scans"
	runnerBodyLimit  = 8 << 20
)

type RunnerHTTPEngineAdapter struct {
	base    string
	token   string
	timeout time.Duration
	client  *http.Client
	exec    *resilience.ResilienceExecutor
}

func NewRunnerHTTPEngineAdapter(base, token string, timeout time.Duration, cfg resilience.ResilienceConfig) *RunnerHTTPEngineAdapter {
	return &RunnerHTTPEngineAdapter{
		base: strings.TrimRight(base, "/"), token: token, timeout: timeout,
		client: resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
		exec:   resilience.NewResilienceExecutor(cfg),
	}
}

func unavailable(msg string, cause error) error {
	return &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: msg, Cause: cause, Retryable: true}
}

type runnerCall struct {
	path  string
	key   string
	retry bool
	span  string
}

func validateOutboundHTTPURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil {
		return &kernel.PortError{Kind: kernel.PortErrorRejected, Message: "invalid outbound adapter URL"}
	}
	return nil
}

func (a *RunnerHTTPEngineAdapter) post(ctx context.Context, call runnerCall, in, out any) error {
	if err := validateOutboundHTTPURL(a.base); err != nil {
		return err
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "encode runner request", Cause: err}
	}
	return instrument.ClientSpan(ctx, call.span, func(ctx context.Context) error {
		return a.exec.Execute(ctx, call.retry, func(callCtx context.Context) error {
			cctx, cancel := context.WithTimeout(callCtx, a.timeout)
			defer cancel()
			return a.roundTrip(cctx, call.path, call.key, raw, out)
		})
	}, attribute.String(contracts.AttrPeerService, contracts.PeerRunner))
}

func (a *RunnerHTTPEngineAdapter) roundTrip(ctx context.Context, path, key string, raw []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base+path, bytes.NewReader(raw))
	if err != nil {
		return unavailable("build runner request", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("Authorization", "Bearer "+a.token)
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, err := a.client.Do(req)
	if err != nil {
		return unavailable("runner unreachable", instrument.FromExternal(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, runnerBodyLimit))
	if err != nil {
		return unavailable("runner response unreadable", instrument.FromExternal(err))
	}
	if resp.StatusCode >= http.StatusInternalServerError || resp.StatusCode == http.StatusTooManyRequests {
		return unavailable("runner unavailable", nil)
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return &kernel.PortError{Kind: kernel.PortErrorRejected, Message: "runner rejected the request"}
	}
	return instrument.FromExternal(json.Unmarshal(body, out))
}

type runnerPlanWire struct {
	Hash     string                      `json:"hash"`
	Scope    string                      `json:"scope"`
	Items    []contracts.PlannedResource `json:"resources"`
	ErrClass string                      `json:"errorClass"`
}

func (a *RunnerHTTPEngineAdapter) Plan(ctx context.Context, req contracts.PlanRequest) (contracts.PlanResult, error) {
	var wire runnerPlanWire
	if err := a.post(ctx, runnerCall{runnerPathPlan, req.Key, true, contracts.SpanEnginePlan}, req, &wire); err != nil {
		return contracts.PlanResult{}, err
	}
	doc := contracts.PlanDoc{Scope: wire.Scope, Resources: wire.Items}
	return contracts.PlanResult{Summary: contracts.PlanSummary{Hash: wire.Hash, Doc: doc}, ErrClass: wire.ErrClass}, nil
}

func (a *RunnerHTTPEngineAdapter) Apply(ctx context.Context, run contracts.Run, id contracts.RunnerIdentity, key string) (contracts.ApplyResult, error) {
	var out contracts.ApplyResult
	body := map[string]any{"runId": run.PublicID, "planHash": run.PlanHash, "stackKey": run.StackKey, "identity": id}
	if err := a.post(ctx, runnerCall{runnerPathApply, key, false, contracts.SpanEngineApply}, body, &out); err != nil {
		return contracts.ApplyResult{}, err
	}
	return out, nil
}

func (a *RunnerHTTPEngineAdapter) Verify(ctx context.Context, run contracts.Run, id contracts.RunnerIdentity, key string) (bool, error) {
	var out struct {
		OK bool `json:"ok"`
	}
	body := map[string]any{"runId": run.PublicID, "stackKey": run.StackKey, "identity": id}
	err := a.post(ctx, runnerCall{runnerPathVerify, key, true, contracts.SpanEngineVerify}, body, &out)
	return out.OK, err
}

type driftWire struct {
	Changes   []contracts.DriftChange `json:"changes"`
	Unmanaged []contracts.Unmanaged   `json:"unmanaged"`
}

func (a *RunnerHTTPEngineAdapter) Drift(ctx context.Context, tenantID, stackKey string, id contracts.RunnerIdentity) (contracts.DriftScan, error) {
	var wire driftWire
	body := map[string]any{"tenantId": tenantID, "stackKey": stackKey, "identity": id, "readOnly": true}
	if err := a.post(ctx, runnerCall{runnerPathDrift, "iac-drift-read:" + tenantID + ":" + stackKey + ":" + id.SessionName, true, contracts.SpanEngineDrift}, body, &wire); err != nil {
		return contracts.DriftScan{}, err
	}
	return contracts.DriftScan{Changes: wire.Changes, Unmanaged: wire.Unmanaged}, nil
}
