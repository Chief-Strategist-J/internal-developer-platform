// Package adapters provides health checker repository adapters.
//
// Architectural Blueprint:
// - Step 11 Adapter: Health checker adapter probing the real database and cache.
// - Spawns adapter and client spans via the instrument library.
// - 100% comment-free function bodies.
package adapters

import (
	"context"
	"errors"
	"time"

	"go.opentelemetry.io/otel/attribute"

	healthContracts "internal-developer-platform/src/features/health-checks/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
)

const databasePingTimeout = 2 * time.Second

type Pinger interface {
	PingContext(ctx context.Context) error
}

type CachePinger interface {
	Ping(ctx context.Context) error
}

type HealthCheckerAdapter struct {
	database Pinger
	cache    CachePinger
}

func NewHealthCheckerAdapter(database Pinger, cache CachePinger) *HealthCheckerAdapter {
	return &HealthCheckerAdapter{database: database, cache: cache}
}

func recordRecovered(ctx context.Context, err error) {
	var origin interface{ OriginSpanID() string }
	if errors.As(err, &origin) {
		instrument.AddEvent(ctx, healthContracts.EventErrorRecovered,
			attribute.String(healthContracts.AttrOriginSpanID, origin.OriginSpanID()),
			attribute.String(healthContracts.AttrRecoveryKind, healthContracts.RecoveryUnhealthyStatus))
	}
}

func (a *HealthCheckerAdapter) GetDatabaseHealth(ctx context.Context) healthContracts.ComponentHealth {
	res, _ := instrument.SpanResult(ctx, healthContracts.SpanAdapterDatabase, func(ctx context.Context) (healthContracts.ComponentHealth, error) {
		if a.database == nil {
			return healthContracts.ComponentHealth{Component: "postgresql", Status: healthContracts.StatusUnhealthy, Message: "database not configured"}, nil
		}
		pingCtx, cancel := context.WithTimeout(ctx, databasePingTimeout)
		defer cancel()
		ping := func(ctx context.Context) error {
			return instrument.Originate(healthContracts.ErrorKindUnavailable, a.database.PingContext(ctx))
		}
		if err := instrument.ClientSpan(pingCtx, healthContracts.SpanDatabasePing, ping); err != nil {
			recordRecovered(ctx, err)
			return healthContracts.ComponentHealth{Component: "postgresql", Status: healthContracts.StatusUnhealthy, Message: "database unreachable"}, nil
		}
		return healthContracts.ComponentHealth{Component: "postgresql", Status: healthContracts.StatusHealthy, Message: "database connection active"}, nil
	}, attribute.String("component", "postgresql"))
	return res
}

func (a *HealthCheckerAdapter) GetCacheHealth(ctx context.Context) healthContracts.ComponentHealth {
	res, _ := instrument.SpanResult(ctx, healthContracts.SpanAdapterCache, func(ctx context.Context) (healthContracts.ComponentHealth, error) {
		if a.cache == nil {
			return healthContracts.ComponentHealth{Component: "redis", Status: healthContracts.StatusUnhealthy, Message: "cache not configured"}, nil
		}
		pingCtx, cancel := context.WithTimeout(ctx, databasePingTimeout)
		defer cancel()
		ping := func(ctx context.Context) error {
			return instrument.Originate(healthContracts.ErrorKindUnavailable, a.cache.Ping(ctx))
		}
		if err := instrument.ClientSpan(pingCtx, healthContracts.SpanCachePing, ping); err != nil {
			recordRecovered(ctx, err)
			return healthContracts.ComponentHealth{Component: "redis", Status: healthContracts.StatusUnhealthy, Message: "cache unreachable"}, nil
		}
		return healthContracts.ComponentHealth{Component: "redis", Status: healthContracts.StatusHealthy, Message: "cache ping ok"}, nil
	}, attribute.String("component", "redis"))
	return res
}
