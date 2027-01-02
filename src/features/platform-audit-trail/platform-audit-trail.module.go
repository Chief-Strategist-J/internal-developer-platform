/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL MODULE (V.3 role 15, G-11, X-05)

 1. Role:
    - Assembles adapter, service and the outbox relay lifecycle; returns the kernel.Module surface.
 2. Invariants:
    - No business logic; lifecycles are returned, never started here (G-11).
    - Zero inline comments below this header.
*/
package platformaudittrail

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	eventsv1 "internal-developer-platform/src/features/platform-audit-trail/internal/api/events/v1"
	restv1 "internal-developer-platform/src/features/platform-audit-trail/internal/api/rest/v1"
	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/domain/rules"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/ports"
	"internal-developer-platform/src/features/platform-audit-trail/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

const hoursPerDay = 24

type ModuleDeps struct {
	DB             *sql.DB
	Config         config.PlatformAuditTrailConfig
	RBACMiddleware *middleware.RBACMiddleware
	Events         EventSource

	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type PlatformAuditTrailModule struct {
	router     *restv1.AuditRouter
	lifecycles []kernel.Lifecycle
	svc        *service.AuditService
	inbox      ports.InboxPort
}

func BuildModule(deps ModuleDeps) *PlatformAuditTrailModule {
	c := deps.Config
	config.ApplyPlatformAuditTrailDefaults(&c)
	adapter := adapters.NewPostgresAdapter(deps.DB, time.Duration(c.RequestTimeoutSeconds)*time.Second)
	svc := service.NewAuditService(adapter, adapter, adapter, rules.NewRedactor(nil), contracts.DefaultRuntime()).
		WithInbox(adapter).
		WithRetention(adapter).
		WithLimits(contracts.Limits{MaxPayloadBytes: c.MaxPayloadBytes, StoreDisabled: !c.IsStoreEnabled()})
	retention := time.Duration(c.OutboxRetentionDays) * hoursPerDay * time.Hour
	relay := lifecycle.NewOutboxRelayLifecycle(svc, relayInterval(c), relayBatchSize(c), retention)
	relay.SetExclusive(db.NewExclusive(deps.DB, relay.Name()))
	router := restv1.NewAuditRouter(restv1.NewAuditHandler(svc), deps.RBACMiddleware).WithIdempotency(deps.IdempotencyMiddleware)
	return &PlatformAuditTrailModule{router: router, lifecycles: withConsumer(relay, deps.Events, svc, c.IsStoreEnabled()), svc: svc, inbox: adapter}
}

func (m *PlatformAuditTrailModule) Record(ctx context.Context, ev AuditEvent) error {
	return m.inbox.RunTenant(ctx, ev.TenantID, func(tx *sql.Tx) error { return m.svc.Record(ctx, tx, ev) })
}

func withConsumer(relay kernel.Lifecycle, source EventSource, consumer eventsv1.Consumer, enabled bool) []kernel.Lifecycle {
	if source == nil || !enabled {
		return []kernel.Lifecycle{relay}
	}
	handler := eventsv1.NewAuditEventsHandler(consumer)
	return []kernel.Lifecycle{relay, lifecycle.NewEventConsumerLifecycle(source, handler.Handle)}
}

func relayInterval(c config.PlatformAuditTrailConfig) time.Duration {
	if c.RelayIntervalSeconds <= 0 {
		return contracts.DefaultRelayInterval
	}
	return time.Duration(c.RelayIntervalSeconds) * time.Second
}

func relayBatchSize(c config.PlatformAuditTrailConfig) int {
	if c.RelayBatchSize <= 0 {
		return contracts.DefaultRelayBatchSize
	}
	return c.RelayBatchSize
}

func (m *PlatformAuditTrailModule) Name() string { return "platform-audit-trail" }

func (m *PlatformAuditTrailModule) RegisterRoutes(mux *http.ServeMux) { m.router.RegisterRoutes(mux) }

func (m *PlatformAuditTrailModule) EventHandlers() []kernel.EventHandler { return nil }

func (m *PlatformAuditTrailModule) Lifecycles() []kernel.Lifecycle { return m.lifecycles }

func (m *PlatformAuditTrailModule) Provides() []string { return nil }
