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
	Resilience          resilience.ResilienceConfig
}

type HTTPIncidentNotifierAdapter struct {
	cfg      NotifierConfig
	client   *http.Client
	bulkhead *resilience.Bulkhead
	breaker  *resilience.CircuitBreaker
}

var _ ports.IncidentNotifierPort = (*HTTPIncidentNotifierAdapter)(nil)

func NewHTTPIncidentNotifierAdapter(cfg NotifierConfig) (*HTTPIncidentNotifierAdapter, error) {
	if !isValidHTTPURL(cfg.PagerDutyEndpoint) || strings.TrimSpace(cfg.PagerDutyRoutingKey) == "" {
		return nil, instrument.NewError("ConfigError", "valid PagerDutyEndpoint and PagerDutyRoutingKey are required")
	}
	if !isValidHTTPURL(cfg.JiraEndpoint) || strings.TrimSpace(cfg.JiraAPIToken) == "" || strings.TrimSpace(cfg.JiraProjectKey) == "" {
		return nil, instrument.NewError("ConfigError", "valid JiraEndpoint, JiraAPIToken, and JiraProjectKey are required")
	}
	if cfg.RequestTimeout <= 0 {
		return nil, instrument.NewError("ConfigError", "notifier RequestTimeout must be positive")
	}
	if err := validateAdapterResilience(cfg.Resilience); err != nil {
		return nil, err
	}
	return &HTTPIncidentNotifierAdapter{
		cfg:      cfg,
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.RequestTimeout, BlockRedirects: true}),
		bulkhead: resilience.NewBulkhead(cfg.Resilience.MaxConcurrentRequests),
		breaker:  resilience.NewCircuitBreaker(cfg.Resilience),
	}, nil
}

func isValidHTTPURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https")
}

func (a *HTTPIncidentNotifierAdapter) DispatchAlert(ctx context.Context, in ports.DispatchAlertInput) (ports.DispatchAlertResult, error) {
	return instrument.ClientSpanResult(ctx, "notifier.slo_management.dispatch", func(c context.Context) (ports.DispatchAlertResult, error) {
		if !a.breaker.Allow() {
			return ports.DispatchAlertResult{Status: contracts.DispatchStatusPendingConfirmation, ErrorDetail: "circuit breaker open"},
				instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "notifier circuit breaker open", Retryable: true})
		}
		release, ok := a.bulkhead.TryAcquire()
		if !ok {
			return ports.DispatchAlertResult{Status: contracts.DispatchStatusPendingConfirmation, ErrorDetail: "bulkhead saturated"},
				instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "notifier bulkhead saturated", Retryable: true})
		}
		defer release()
		if in.Dispatch.Channel == contracts.AlertChannelJira {
			return a.dispatchJira(c, in)
		}
		return a.dispatchPagerDuty(c, in)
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
	return a.sendJSONPost(ctx, strings.TrimRight(a.cfg.PagerDutyEndpoint, "/"), "", raw, in.IdempotencyKey)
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
	Project     jiraKeyRef   `json:"project"`
	Summary     string       `json:"summary"`
	Description string       `json:"description"`
	IssueType   jiraNameRef  `json:"issuetype"`
	Labels      []string     `json:"labels"`
}

type jiraKeyRef struct {
	Key string `json:"key"`
}

type jiraNameRef struct {
	Name string `json:"name"`
}

func (a *HTTPIncidentNotifierAdapter) dispatchJira(ctx context.Context, in ports.DispatchAlertInput) (ports.DispatchAlertResult, error) {
	existingKey, res, err := a.findExistingJiraIssue(ctx, in.IdempotencyKey)
	if err != nil {
		return res, err
	}
	if existingKey != "" {
		a.breaker.RecordSuccess()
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
	return a.sendJSONPost(ctx, u, "Bearer "+a.cfg.JiraAPIToken, raw, "")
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
		a.breaker.RecordFailure()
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
		a.breaker.RecordFailure()
		return "", ports.DispatchAlertResult{Status: contracts.DispatchStatusPendingConfirmation, ErrorDetail: rErr.Error()},
			instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "jira search read failed", Cause: rErr, Retryable: true})
	}
	var out jiraSearchResp
	if uErr := json.Unmarshal(raw, &out); uErr != nil {
		a.breaker.RecordFailure()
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
		a.breaker.RecordFailure()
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
	a.breaker.RecordSuccess()
	raw, rErr := io.ReadAll(io.LimitReader(resp.Body, maxNotifierRespBytes))
	if rErr != nil {
		return ports.DispatchAlertResult{Status: contracts.DispatchStatusDispatched, ExternalRef: fallbackRef}, nil
	}
	extRef := extractExternalRef(raw, fallbackRef)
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
			instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: msg, Retryable: true}), true
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		msg := fmt.Sprintf("notifier auth failed HTTP %d", resp.StatusCode)
		return ports.DispatchAlertResult{Status: contracts.DispatchStatusFailedTerminal, ErrorDetail: msg},
			instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorRejected, Message: msg}), true
	}
	a.breaker.RecordFailure()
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
	return 30 * time.Second
}

type genericNotifierResp struct {
	DedupKey string `json:"dedup_key"`
	Key      string `json:"key"`
	ID       string `json:"id"`
}

func extractExternalRef(raw []byte, fallback string) string {
	var parsed genericNotifierResp
	if err := json.Unmarshal(raw, &parsed); err != nil {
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
