/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GENERIC WEBHOOK NOTIFIER ADAPTER (V.3 role 11, RB-04, RB-12, OB v4.0)

1. Purpose:
   - Implements ports.NotifierPort by posting the notification as JSON to a configured webhook URL,
     authenticated with the configured routing key as a bearer secret.
2. Invariants:
   - URL, secret and timeout come from config; redirects are blocked.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"net/http"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
)

type WebhookNotifierAdapter struct {
	url      string
	secret   string
	client   *http.Client
	executor *resilience.ResilienceExecutor
}

func NewWebhookNotifierAdapter(url, secret string, timeout time.Duration) *WebhookNotifierAdapter {
	return &WebhookNotifierAdapter{
		url:      url,
		secret:   secret,
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
		executor: newAdapterExecutor("automated-rollback-notifier"),
	}
}

func (a *WebhookNotifierAdapter) Notify(ctx context.Context, n contracts.Notification) error {
	body := map[string]string{
		"tenantId": n.TenantID, "serviceName": n.ServiceName, "rollbackId": n.PublicID, "summary": n.Summary,
		"ruleId": string(n.RuleID), "revertPrUrl": n.RevertPRURL, "forensicBundleRef": n.ForensicBundle,
	}
	return postNotification(ctx, a.client, a.executor, notifyTarget{url: a.url, name: "webhook", headers: map[string]string{"Authorization": "Bearer " + a.secret}}, body)
}
