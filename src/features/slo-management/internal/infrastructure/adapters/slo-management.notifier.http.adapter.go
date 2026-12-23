/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PAGERDUTY & JIRA INCIDENT NOTIFIER ADAPTER (I-43, I-44, I-156..158)

 1. Role:
    - Dispatches Critical/Severe burn-rate pages to PagerDuty Events v2 (/v2/enqueue) using dedup_key,
    and Slow-burn sprint review tickets to Jira REST (/rest/api/3/search check-then-act before /rest/api/3/issue).
 2. Invariants:
    - Uses resilience.NewHTTPClient (BlockRedirects: true), Bulkhead, and CircuitBreaker.
    - HTTP 429 honors Retry-After and returns PortErrorUnavailable WITHOUT tripping the circuit breaker (I-44).
    - HTTP timeout or 5xx returns DispatchStatusPendingConfirmation (I-43); 401/403 fails closed without retry.
    - Zero comments below package declaration; <= 30 non-blank lines and <= 5 params per function.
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
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const maxNotifierRespBytes int64 = 1 << 20

type NotifierConfig struct {
	PagerDutyEndpoint   string
	PagerDutyRoutingKey string
	JiraEndpoint        string
	JiraAPIToken        string
	JiraProjectKey      string
	RequestTimeout      time.Duration
	AllowedHosts        []string
	Resilience          resilience.ResilienceConfig
}

type HTTPIncidentNotifierAdapter struct {
	cfg      NotifierConfig
	client   *http.Client
	executor *resilience.ResilienceExecutor
}

var _ ports.IncidentNotifierPort = (*HTTPIncidentNotifierAdapter)(nil)

func NewHTTPIncidentNotifierAdapter(cfg NotifierConfig) (*HTTPIncidentNotifierAdapter, error) {
	if !isValidNotifierURL(cfg.PagerDutyEndpoint, cfg.AllowedHosts) || strings.TrimSpace(cfg.PagerDutyRoutingKey) == "" {
		return nil, instrument.NewError("ConfigError", "valid PagerDutyEndpoint and PagerDutyRoutingKey are required")
	}
	if !isValidNotifierURL(cfg.JiraEndpoint, cfg.AllowedHosts) || strings.TrimSpace(cfg.JiraAPIToken) == "" || strings.TrimSpace(cfg.JiraProjectKey) == "" {
		return nil, instrument.NewError("ConfigError", "valid JiraEndpoint, JiraAPIToken, and JiraProjectKey are required")
	}
	if cfg.RequestTimeout <= 0 {
		return nil, instrument.NewError("ConfigError", "notifier RequestTimeout must be positive")
	}
	if err := validateAdapterResilience(cfg.Resilience); err != nil {
		return nil, err
	}
	resCfg := notifierResilienceConfig(cfg.Resilience)
	return &HTTPIncidentNotifierAdapter{
		cfg:      cfg,
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.RequestTimeout, BlockRedirects: true}),
		executor: resilience.NewResilienceExecutor(resCfg),
	}, nil
}

func notifierResilienceConfig(cfg resilience.ResilienceConfig) resilience.ResilienceConfig {
	if cfg.IntegrationID == "" {
		cfg.IntegrationID = "slo-management-notifier"
	}
	if cfg.KillSwitchKey == "" {
		cfg.KillSwitchKey = "slo-management-notifier"
	}
	return cfg
}

func isValidNotifierURL(raw string, allowed []string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https") && isAllowedAdapterHost(parsed.Hostname(), allowed)
}

func (a *HTTPIncidentNotifierAdapter) DispatchAlert(ctx context.Context, in ports.DispatchAlertInput) (ports.DispatchAlertResult, error) {
	return instrument.ClientSpanResult(ctx, "notifier.slo_management.dispatch", func(c context.Context) (ports.DispatchAlertResult, error) {
		var res ports.DispatchAlertResult
		err := a.executor.Execute(c, false, func(execCtx context.Context) error {
			var dErr error
			if in.Dispatch.Channel == contracts.AlertChannelJira {
				res, dErr = a.dispatchJira(execCtx, in)
				return dErr
			}
			res, dErr = a.dispatchPagerDuty(execCtx, in)
			return dErr
		})
		if err != nil && res.Status == "" {
			res = ports.DispatchAlertResult{Status: contracts.DispatchStatusPendingConfirmation, ErrorDetail: err.Error()}
		}
		return res, err
	}, attribute.String("tenant.id", in.TenantID), attribute.String("slo.id", in.SLO.ID), attribute.String("alert.channel", string(in.Dispatch.Channel)))
}

type pdPayloadBody struct {
	Summary  string `json:"summary"`
	Source   string `json:"source"`
	Severity string `json:"severity"`
	Group    string `json:"group"`
}

type pdEventRequest struct {
	RoutingKey  string        `json:"routing_key"`
	EventAction string        `json:"event_action"`
	DedupKey    string        `json:"dedup_key"`
	Payload     pdPayloadBody `json:"payload"`
}

func (a *HTTPIncidentNotifierAdapter) dispatchPagerDuty(ctx context.Context, in ports.DispatchAlertInput) (ports.DispatchAlertResult, error) {
	sev := "error"
	if in.Dispatch.Severity == contracts.BurnClassCritical {
		sev = "critical"
	}
	reqBody := pdEventRequest{
		RoutingKey: a.cfg.PagerDutyRoutingKey, EventAction: "trigger", DedupKey: in.IdempotencyKey,
		Payload: pdPayloadBody{Summary: in.Summary, Source: "idp-slo-management", Severity: sev, Group: in.SLO.OwnerGroup},
	}
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return ports.DispatchAlertResult{Status: contracts.DispatchStatusFailedTerminal, ErrorDetail: err.Error()}, instrument.FromExternal(err)
	}
	return instrument.ClientSpanResult(ctx, "POST pagerduty enqueue", func(c context.Context) (ports.DispatchAlertResult, error) {
		return a.sendJSONPost(c, strings.TrimRight(a.cfg.PagerDutyEndpoint, "/"), "", raw, in.IdempotencyKey)
	})
}

type jiraSearchResp struct {
	Issues []struct {
		Key string `json:"key"`
	} `json:"issues"`
}

type jiraIssueReq struct {
	Fields jiraIssueFields `json:"fields"`
}

type jiraIssueFields struct {
	Project     jiraKeyRef  `json:"project"`
	Summary     string      `json:"summary"`
	Description string      `json:"description"`
	IssueType   jiraNameRef `json:"issuetype"`
	Labels      []string    `json:"labels"`
}

type jiraKeyRef struct {
	Key string `json:"key"`
}

type jiraNameRef struct {
	Name string `json:"name"`
}

func (a *HTTPIncidentNotifierAdapter) dispatchJira(ctx context.Context, in ports.DispatchAlertInput) (ports.DispatchAlertResult, error) {
	var existingKey string
	var res ports.DispatchAlertResult
	err := instrument.ClientSpan(ctx, "GET jira search_issue", func(c context.Context) error {
		var sErr error
		existingKey, res, sErr = a.findExistingJiraIssue(c, in.IdempotencyKey)
		return sErr
	})
	if err != nil {
		return res, err
	}
	if existingKey != "" {
		return ports.DispatchAlertResult{Status: contracts.DispatchStatusDispatched, ExternalRef: existingKey}, nil
	}
	body := jiraIssueReq{Fields: jiraIssueFields{
		Project: jiraKeyRef{Key: a.cfg.JiraProjectKey}, Summary: in.Summary,
		Description: fmt.Sprintf("SLO slow burn detected. IdempotencyKey: %s", in.IdempotencyKey),
		IssueType:   jiraNameRef{Name: "Task"}, Labels: []string{"slo-slow-burn", in.SLO.ServiceName, in.IdempotencyKey},
	}}
	raw, mErr := json.Marshal(body)
	if mErr != nil {
		return ports.DispatchAlertResult{Status: contracts.DispatchStatusFailedTerminal, ErrorDetail: mErr.Error()}, instrument.FromExternal(mErr)
	}
	u := strings.TrimRight(a.cfg.JiraEndpoint, "/") + "/rest/api/3/issue"
	return instrument.ClientSpanResult(ctx, "POST jira create_issue", func(c context.Context) (ports.DispatchAlertResult, error) {
		return a.sendJSONPost(c, u, "Bearer "+a.cfg.JiraAPIToken, raw, "")
	})
}

func (a *HTTPIncidentNotifierAdapter) findExistingJiraIssue(ctx context.Context, idempKey string) (string, ports.DispatchAlertResult, error) {
	jql := fmt.Sprintf("labels = %q", idempKey)
	u := strings.TrimRight(a.cfg.JiraEndpoint, "/") + "/rest/api/3/search?jql=" + url.QueryEscape(jql)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", ports.DispatchAlertResult{Status: contracts.DispatchStatusFailedTerminal}, instrument.FromExternal(err)
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.JiraAPIToken)
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, doErr := a.client.Do(req)
	if doErr != nil {
		return "", ports.DispatchAlertResult{Status: contracts.DispatchStatusPendingConfirmation, ErrorDetail: doErr.Error()},
			instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "jira search ambiguous", Cause: doErr, Retryable: true})
	}
	defer resp.Body.Close()
	return a.parseJiraSearchResponse(resp)
}

func (a *HTTPIncidentNotifierAdapter) parseJiraSearchResponse(resp *http.Response) (string, ports.DispatchAlertResult, error) {
	if res, pErr, handled := a.handleNon2xxStatus(resp); handled {
		return "", res, pErr
	}
	raw, rErr := io.ReadAll(io.LimitReader(resp.Body, maxNotifierRespBytes))
	if rErr != nil {
		return "", ports.DispatchAlertResult{Status: contracts.DispatchStatusPendingConfirmation, ErrorDetail: rErr.Error()},
			instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "jira search read failed", Cause: rErr, Retryable: true})
	}
	var out jiraSearchResp
	if uErr := json.Unmarshal(raw, &out); uErr != nil {
		return "", ports.DispatchAlertResult{Status: contracts.DispatchStatusPendingConfirmation, ErrorDetail: uErr.Error()}, instrument.FromExternal(uErr)
	}
	if len(out.Issues) > 0 {
		return out.Issues[0].Key, ports.DispatchAlertResult{}, nil
	}
	return "", ports.DispatchAlertResult{}, nil
}

func (a *HTTPIncidentNotifierAdapter) sendJSONPost(
	ctx context.Context,
	targetURL string,
	authHeader string,
	raw []byte,
	fallbackRef string,
) (ports.DispatchAlertResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(raw))
	if err != nil {
		return ports.DispatchAlertResult{Status: contracts.DispatchStatusFailedTerminal, ErrorDetail: err.Error()}, instrument.FromExternal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, doErr := a.client.Do(req)
	if doErr != nil {
		return ports.DispatchAlertResult{Status: contracts.DispatchStatusPendingConfirmation, ErrorDetail: doErr.Error()},
			instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "notifier timeout or network failure", Cause: doErr, Retryable: true})
	}
	defer resp.Body.Close()
	return a.handlePostResponse(resp, fallbackRef)
}

func (a *HTTPIncidentNotifierAdapter) handlePostResponse(resp *http.Response, fallbackRef string) (ports.DispatchAlertResult, error) {
	if res, pErr, handled := a.handleNon2xxStatus(resp); handled {
		return res, pErr
	}
	raw, rErr := io.ReadAll(io.LimitReader(resp.Body, maxNotifierRespBytes))
	if rErr != nil {
		recordRefFallback(resp.Request.Context(), instrument.FromExternal(rErr))
		return ports.DispatchAlertResult{Status: contracts.DispatchStatusDispatched, ExternalRef: fallbackRef}, nil
	}
	extRef := extractExternalRef(resp.Request.Context(), raw, fallbackRef)
	return ports.DispatchAlertResult{Status: contracts.DispatchStatusDispatched, ExternalRef: extRef}, nil
}

func (a *HTTPIncidentNotifierAdapter) handleNon2xxStatus(resp *http.Response) (ports.DispatchAlertResult, error, bool) {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return ports.DispatchAlertResult{}, nil, false
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
		msg := fmt.Sprintf("notifier rate limited (429); retry after %s", retryAfter)
		return ports.DispatchAlertResult{Status: contracts.DispatchStatusPendingConfirmation, ErrorDetail: msg},
			instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorThrottled, Message: msg, RetryAfter: retryAfter, Retryable: true}), true
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		msg := fmt.Sprintf("notifier auth failed HTTP %d", resp.StatusCode)
		return ports.DispatchAlertResult{Status: contracts.DispatchStatusFailedTerminal, ErrorDetail: msg},
			instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorRejected, Message: msg}), true
	}
	status := contracts.DispatchStatusPendingConfirmation
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		status = contracts.DispatchStatusFailedTerminal
	}
	msg := fmt.Sprintf("notifier returned HTTP %d", resp.StatusCode)
	return ports.DispatchAlertResult{Status: status, ErrorDetail: msg},
		instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: msg, Retryable: resp.StatusCode >= 500}), true
}

func parseRetryAfter(raw string) time.Duration {
	secs, err := strconv.Atoi(strings.TrimSpace(raw))
	if err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	return 0
}

type genericNotifierResp struct {
	DedupKey string `json:"dedup_key"`
	Key      string `json:"key"`
	ID       string `json:"id"`
}

func recordRefFallback(ctx context.Context, err error) {
	instrument.AddEvent(ctx, "error.recovered",
		attribute.String("recovery.kind", "fallback_external_ref"), attribute.String("exception.message", err.Error()))
}

func extractExternalRef(ctx context.Context, raw []byte, fallback string) string {
	var parsed genericNotifierResp
	if err := json.Unmarshal(raw, &parsed); err != nil {
		recordRefFallback(ctx, instrument.FromExternal(err))
		return fallback
	}
	if parsed.Key != "" {
		return parsed.Key
	}
	if parsed.DedupKey != "" {
		return parsed.DedupKey
	}
	if parsed.ID != "" {
		return parsed.ID
	}
	return fallback
}
