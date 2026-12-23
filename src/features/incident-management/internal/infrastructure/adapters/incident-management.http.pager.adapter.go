/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT HTTP PAGER ADAPTER (V.3 role 11, I-05, I-146, H-30, H-31)

 1. Role:
    - PagerDuty Events API v2 and Opsgenie Alert API, chosen by the target's provider.
 2. Invariants:
    - Redirects are blocked; errors never carry the routing key or the response body.
    - HTTP outcomes map to kernel.PortError kinds: 400 -> invalid, 401/403 -> credential, 429 -> throttled (preserving Retry-After), 5xx/pre-send -> unavailable, post-send timeout -> unknown.
    - Zero inline comments below this header.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	pagerDutyTrigger  = "trigger"
	opsgenieKeyScheme = "GenieKey "
	opsgenieMaxTitle  = 130
)

var pagerDutySeverity = map[string]string{contracts.Sev1: "critical", contracts.Sev2: "error", contracts.Sev3: "warning", contracts.Sev4: "info"}

var opsgeniePriority = map[string]string{contracts.Sev1: "P1", contracts.Sev2: "P2", contracts.Sev3: "P3", contracts.Sev4: "P4"}

type HTTPPager struct {
	client       *http.Client
	pagerDutyURL string
	opsgenieURL  string
}

func NewHTTPPager(cfg contracts.Config, transport http.RoundTripper) *HTTPPager {
	client := resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.PagerTimeout, BlockRedirects: true, Transport: transport})
	return &HTTPPager{client: client, pagerDutyURL: cfg.PagerDutyURL, opsgenieURL: cfg.OpsgenieURL}
}

func (p *HTTPPager) Page(ctx context.Context, target contracts.Target, page contracts.Page) error {
	switch target.Provider {
	case contracts.ProviderPagerDuty:
		return instrument.ClientSpan(ctx, contracts.SpanPagerDuty, func(ctx context.Context) error {
			return p.post(ctx, p.pagerDutyURL, "", pagerDutyBody(target.Key, page))
		})
	case contracts.ProviderOpsgenie:
		return instrument.ClientSpan(ctx, contracts.SpanOpsgenie, func(ctx context.Context) error {
			return p.post(ctx, p.opsgenieURL, opsgenieKeyScheme+target.Key, opsgenieBody(page))
		})
	}
	return instrument.Originate(contracts.ErrorType(contracts.ErrNoTarget), contracts.ErrNoTarget)
}

func pagerDutyBody(key string, page contracts.Page) map[string]any {
	return map[string]any{
		"routing_key": key, "event_action": pagerDutyTrigger, "dedup_key": page.DedupKey,
		"payload": map[string]any{
			"summary": page.Summary, "source": page.Source, "severity": pagerDutySeverity[page.Severity],
			"custom_details": map[string]string{"incidentId": page.IncidentID},
		},
	}
}

func opsgenieBody(page contracts.Page) map[string]any {
	title := []rune(page.Summary)
	title = title[:min(len(title), opsgenieMaxTitle)]
	return map[string]any{
		"message": string(title), "alias": page.DedupKey, "priority": opsgeniePriority[page.Severity],
		"source": page.Source, "details": map[string]string{"incidentId": page.IncidentID},
	}
}

func pagerPortError(kind kernel.PortErrorKind, message string, cause error) error {
	portErr := kernel.NewPortError(kind, message, cause)
	return instrument.Originate(contracts.ErrorType(portErr), portErr)
}

func pagerStatusKind(status int) kernel.PortErrorKind {
	switch {
	case status == http.StatusBadRequest:
		return kernel.PortErrorInvalid
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return kernel.PortErrorCredential
	case status == http.StatusNotFound:
		return kernel.PortErrorNotFound
	case status == http.StatusConflict:
		return kernel.PortErrorConflict
	case status == http.StatusTooManyRequests:
		return kernel.PortErrorThrottled
	case status == http.StatusRequestTimeout || status >= http.StatusInternalServerError:
		return kernel.PortErrorUnavailable
	case status >= http.StatusMultipleChoices && status < http.StatusBadRequest:
		return kernel.PortErrorUnavailable
	default:
		return kernel.PortErrorRejected
	}
}

func parseRetryAfter(raw string) time.Duration {
	trimmed := strings.TrimSpace(raw)
	if seconds, err := strconv.Atoi(trimmed); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(trimmed); err == nil {
		if delay := time.Until(at); delay > 0 {
			return delay
		}
	}
	return 0
}

func pagerStatusError(res *http.Response) error {
	kind := pagerStatusKind(res.StatusCode)
	portErr := kernel.NewPortError(kind, fmt.Sprintf("pager answered %d", res.StatusCode), nil)
	if kind == kernel.PortErrorThrottled {
		portErr.RetryAfter = parseRetryAfter(res.Header.Get("Retry-After"))
	}
	return instrument.Originate(contracts.ErrorType(portErr), portErr)
}

func isDialError(err error) bool {
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Op == "dial"
}

func isTimeoutError(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
}

func pagerTransportError(err error) error {
	if !isDialError(err) && isTimeoutError(err) {
		return pagerPortError(kernel.PortErrorUnknown, "pager request timed out", err)
	}
	return pagerPortError(kernel.PortErrorUnavailable, "pager transport failed", err)
}

func (p *HTTPPager) post(ctx context.Context, url, authorization string, body any) error {
	if ctx.Err() != nil {
		return pagerPortError(kernel.PortErrorUnavailable, "pager context closed before send", ctx.Err())
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return pagerPortError(kernel.PortErrorInvalid, "pager payload encoding failed", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return pagerPortError(kernel.PortErrorUnavailable, "pager request build failed", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := p.client.Do(req)
	if err != nil {
		return pagerTransportError(err)
	}
	defer res.Body.Close()
	instrument.SetAttrs(ctx, attribute.Int(instrument.AttrHTTPStatusCode, res.StatusCode))
	if res.StatusCode >= http.StatusMultipleChoices {
		return pagerStatusError(res)
	}
	return nil
}
