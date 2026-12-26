/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE WEBHOOK PUBLISHER ADAPTER (V.3 role 11, R-01, I-146)

1. Purpose:
   - REAL PublisherPort that POSTs each outbox event as JSON to the configured event gateway URL with Idempotency-Key = event id.
2. Invariants:
   - Timeout comes from config and the caller deadline; any non-2xx or transport error is a typed unavailable PortError so the relay leaves the event unpublished.
   - Zero inline comments below this header.
*/

package adapters

import (
	"bytes"
	"context"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
)

type WebhookPublisherAdapter struct {
	url     string
	token   string
	timeout time.Duration
	client  *http.Client
	exec    *resilience.ResilienceExecutor
}

func NewWebhookPublisherAdapter(url, token string, timeout time.Duration, cfg resilience.ResilienceConfig) *WebhookPublisherAdapter {
	return &WebhookPublisherAdapter{
		url: url, token: token, timeout: timeout,
		client: resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
		exec:   resilience.NewResilienceExecutor(cfg),
	}
}

func (a *WebhookPublisherAdapter) Publish(ctx context.Context, ev contracts.OutboxEvent) error {
	if err := validateOutboundHTTPURL(a.url); err != nil {
		return err
	}
	return instrument.ClientSpan(ctx, contracts.SpanPublisherDeliver, func(ctx context.Context) error {
		return a.exec.Execute(ctx, true, func(callCtx context.Context) error {
			cctx, cancel := context.WithTimeout(callCtx, a.timeout)
			defer cancel()
			return a.send(cctx, ev)
		})
	}, attribute.String(contracts.AttrPeerService, contracts.PeerPublisher))
}

func (a *WebhookPublisherAdapter) send(ctx context.Context, ev contracts.OutboxEvent) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.url, bytes.NewReader(ev.Payload))
	if err != nil {
		return unavailable("build publish request", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", ev.ID)
	req.Header.Set("X-Event-Type", ev.EventType)
	req.Header.Set("X-Tenant-Id", ev.TenantID)
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, err := a.client.Do(req)
	if err != nil {
		return unavailable("event gateway unreachable", instrument.FromExternal(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return unavailable("event gateway rejected the event", nil)
	}
	return nil
}
