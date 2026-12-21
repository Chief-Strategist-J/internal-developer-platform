/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PAGERDUTY EVENTS V2 NOTIFIER ADAPTER (V.3 role 11, RB-04, RB-12, OB v4.0)

1. Purpose:
   - Implements ports.NotifierPort by posting a trigger event to the PagerDuty Events API v2 enqueue endpoint,
     carrying the revert PR and forensic bundle links as custom details and links.
2. Invariants:
   - URL, routing key and timeout come from config (routing key via secret env); redirects are blocked.
   - Zero inline comments below this header.
*/

package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	pagerDutyEventAction = "trigger"
	pagerDutySeverity    = "critical"
	pagerDutySource      = "idp-automated-rollback"
)

type PagerDutyNotifierAdapter struct {
	url        string
	routingKey string
	client     *http.Client
	executor   *resilience.ResilienceExecutor
}

func NewPagerDutyNotifierAdapter(url, routingKey string, timeout time.Duration) *PagerDutyNotifierAdapter {
	return &PagerDutyNotifierAdapter{
		url:        url,
		routingKey: routingKey,
		client:     resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
		executor:   newAdapterExecutor("automated-rollback-notifier"),
	}
}

func pagerDutyBody(routingKey string, n contracts.Notification) map[string]any {
	links := []map[string]string{}
	for _, l := range []string{n.RevertPRURL, n.ForensicBundle} {
		if l != "" {
			links = append(links, map[string]string{"href": l, "text": l})
		}
	}
	return map[string]any{
		"routing_key": routingKey, "event_action": pagerDutyEventAction, "dedup_key": n.PublicID,
		"payload": map[string]any{
			"summary": n.Summary, "source": pagerDutySource, "severity": pagerDutySeverity, "component": n.ServiceName,
			"custom_details": map[string]string{"tenantId": n.TenantID, "ruleId": string(n.RuleID), "revertPrUrl": n.RevertPRURL, "forensicBundleRef": n.ForensicBundle},
		},
		"links": links,
	}
}

func (a *PagerDutyNotifierAdapter) Notify(ctx context.Context, n contracts.Notification) error {
	return postNotification(ctx, a.client, a.executor, notifyTarget{url: a.url, name: "pagerduty"}, pagerDutyBody(a.routingKey, n))
}

type notifyTarget struct {
	url     string
	name    string
	headers map[string]string
}

func postNotification(ctx context.Context, client *http.Client, exec *resilience.ResilienceExecutor, tgt notifyTarget, body any) error {
	target, url, headers := tgt.name, tgt.url, tgt.headers
	start := time.Now()
	err := instrument.ClientSpan(ctx, "POST oncall_notifier "+target, func(cctx context.Context) error {
		if uErr := validateOutboundURL(url); uErr != nil {
			return uErr
		}
		payload, mErr := json.Marshal(body)
		if mErr != nil {
			return instrument.FromExternal(mErr)
		}
		return exec.Execute(cctx, false, func(execCtx context.Context) error {
			return doNotificationPost(execCtx, client, url, headers, payload)
		})
	})
	return recordCPMetric("automated-rollback-oncall-notifier", target, start, err)
}

func doNotificationPost(ctx context.Context, client *http.Client, url string, headers map[string]string, payload []byte) error {
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if reqErr != nil {
		return instrument.FromExternal(reqErr)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, doErr := client.Do(req)
	if doErr != nil {
		return instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("on-call notification failed"))
	}
	defer func() { _ = resp.Body.Close() }()
	if kind := gitProviderErrorKind(resp.StatusCode); kind != "" {
		return instrument.NewError(kind, fmt.Sprintf("on-call notifier returned status %d", resp.StatusCode))
	}
	return nil
}
