/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT HTTP PAGER ADAPTER (V.3 role 11, I-05, I-146)

 1. Role:
    - PagerDuty Events API v2 and Opsgenie Alert API, chosen by the target's provider.
 2. Invariants:
    - Redirects are blocked; errors never carry the routing key or the response body.
    - Zero inline comments below this header.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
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
		return p.post(ctx, p.pagerDutyURL, "", pagerDutyBody(target.Key, page))
	case contracts.ProviderOpsgenie:
		return p.post(ctx, p.opsgenieURL, opsgenieKeyScheme+target.Key, opsgenieBody(page))
	}
	return contracts.ErrNoTarget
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

func (p *HTTPPager) post(ctx context.Context, url, authorization string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("%w: %w", contracts.ErrPagerFailed, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", contracts.ErrPagerFailed, err)
	}
	defer res.Body.Close()
	if res.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("%w: status %d", contracts.ErrPagerFailed, res.StatusCode)
	}
	return nil
}
