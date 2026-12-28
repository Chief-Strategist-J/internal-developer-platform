/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE OUTBOX RELAY SUB-SERVICE (V.3 role 06, G-09, G-10)

1. Purpose:
   - Publishes unpublished outbox events through the PublisherPort and marks each published only after the publisher accepted it.
2. Invariants:
   - With no publisher the relay refuses to run and marks nothing; a publish failure stops the batch and leaves the event unpublished.
   - Delivery is at-least-once with a stable event id so consumers deduplicate.
   - Zero inline comments below this header.
*/

package service

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *InfrastructureAsCodeService) RelayOutbox(ctx context.Context, limit int) (int, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"relay_outbox", func(ctx context.Context) (int, error) {
		return s.relayOutbox(ctx, limit)
	})
}

func (s *InfrastructureAsCodeService) relayOutbox(ctx context.Context, limit int) (int, error) {
	if s.deps.Publish == nil {
		return 0, contracts.ErrNotConfigured
	}
	events, err := s.deps.Repo.PlatformFetchUnpublished(ctx, limit)
	if err != nil {
		return 0, translate(err)
	}
	published := 0
	for _, ev := range events {
		if err = s.publishEvent(ctx, ev); err != nil {
			return published, err
		}
		if err = s.deps.Repo.PlatformMarkPublished(ctx, ev.ID, s.deps.Now()); err != nil {
			return published, translate(err)
		}
		published++
	}
	return published, nil
}

func (s *InfrastructureAsCodeService) publishEvent(ctx context.Context, ev contracts.OutboxEvent) error {
	instrument.AddLink(ctx, ev.TraceContext)
	return instrument.ProducerSpan(instrument.ExtractMap(ctx, ev.TraceContext), contracts.SpanOutboxPublish, func(ctx context.Context) error {
		return s.deps.Publish.Publish(ctx, ev)
	}, attribute.String(contracts.AttrEventType, ev.EventType), attribute.String(contracts.AttrEventID, ev.ID))
}
