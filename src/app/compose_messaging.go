/*
ALGORITHM & ARCHITECTURE BLUEPRINT: EVENT BROKER COMPOSITION (X-05)

 1. Role:
    - Builds the broker publisher and adapts each feature's outbox event to it.
 2. Invariants:
    - No url means no publisher: features keep their events in the outbox.
    - Zero inline comments below this header.
*/
package app

import (
	"context"
	"encoding/json"
	"time"

	automatedrollback "internal-developer-platform/src/features/automated-rollback"
	secretsmanagement "internal-developer-platform/src/features/secrets-management"
	sourcecontrolintegration "internal-developer-platform/src/features/source-control-integration"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/messaging"
)

type secretsPublisher struct{ broker *messaging.Publisher }

func (p secretsPublisher) Publish(ctx context.Context, ev secretsmanagement.OutboxEvent) error {
	return p.broker.Publish(ctx, secretsEnvelope(ev))
}

func secretsEnvelope(ev secretsmanagement.OutboxEvent) messaging.Event {
	return messaging.Event{
		ID: ev.ID, Source: "secrets-management", Type: ev.Type, Subject: ev.AggregateType + "/" + ev.AggregateID,
		Time: ev.OccurredAt, TenantID: ev.TenantID, Traceparent: ev.Headers.Traceparent, Data: ev.Payload,
	}
}

type rollbackPublisher struct{ broker *messaging.Publisher }

func (p rollbackPublisher) Publish(ctx context.Context, rec automatedrollback.OutboxRecord) error {
	return p.broker.Publish(ctx, messaging.Event{
		ID: rec.ID, Source: "automated-rollback", Type: rec.EventType, Subject: rec.AggregateID,
		Time: rec.OccurredAt, TenantID: rec.TenantID, Data: json.RawMessage(rec.Payload),
	})
}

func connectBroker(c config.MessagingConfig) (*messaging.Publisher, error) {
	if c.URL == "" {
		return nil, nil
	}
	return messaging.Connect(messaging.Config{
		URL: c.URL, Stream: c.Stream, Subject: c.Subject, Retention: time.Duration(c.RetentionHours) * time.Hour,
	})
}

func secretsEvents(broker *messaging.Publisher) secretsmanagement.EventPublisher {
	if broker == nil {
		return nil
	}
	return secretsPublisher{broker: broker}
}

func rollbackEvents(broker *messaging.Publisher) automatedrollback.EventPublisher {
	if broker == nil {
		return nil
	}
	return rollbackPublisher{broker: broker}
}

type sourceControlPublisher struct{ broker *messaging.Publisher }

func (p sourceControlPublisher) Publish(ctx context.Context, ev sourcecontrolintegration.OutboxEvent) error {
	return p.broker.Publish(ctx, messaging.Event{
		ID: ev.ID, Source: "source-control-integration", Type: ev.Type, Subject: ev.AggregateType + "/" + ev.AggregateID,
		Time: ev.OccurredAt, TenantID: ev.TenantID, Traceparent: ev.Headers.Traceparent, Data: ev.Payload,
	})
}

func sourceControlEvents(broker *messaging.Publisher) sourcecontrolintegration.EventPublisher {
	if broker == nil {
		return nil
	}
	return sourceControlPublisher{broker: broker}
}
