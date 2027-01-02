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
	"errors"
	"fmt"
	"time"

	automatedrollback "internal-developer-platform/src/features/automated-rollback"
	gitopsreconciliation "internal-developer-platform/src/features/gitops-reconciliation"
	platformaudittrail "internal-developer-platform/src/features/platform-audit-trail"
	secretsmanagement "internal-developer-platform/src/features/secrets-management"
	sourcecontrolintegration "internal-developer-platform/src/features/source-control-integration"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/shared/kernel"
)

type secretsPublisher struct{ broker *messaging.Publisher }

func (p secretsPublisher) Publish(ctx context.Context, ev secretsmanagement.OutboxEvent) error {
	return p.broker.PublishTraced(ctx, secretsEnvelope(ev))
}

func secretsEnvelope(ev secretsmanagement.OutboxEvent) messaging.Event {
	return messaging.Event{
		ID: ev.ID, Source: "secrets-management", Type: ev.Type, Subject: ev.AggregateType + "/" + ev.AggregateID,
		Time: ev.OccurredAt, TenantID: ev.TenantID, Traceparent: ev.Headers.Traceparent, Data: ev.Payload,
	}
}

type rollbackPublisher struct{ broker *messaging.Publisher }

func (p rollbackPublisher) Publish(ctx context.Context, rec automatedrollback.OutboxRecord) error {
	return p.broker.PublishTraced(ctx, messaging.Event{
		ID: rec.ID, Source: "automated-rollback", Type: rec.EventType, Subject: rec.AggregateID,
		Time: rec.OccurredAt, TenantID: rec.TenantID, Traceparent: payloadTraceparent(rec.Payload), Data: json.RawMessage(rec.Payload),
	})
}

func payloadTraceparent(payload []byte) string {
	var envelope struct {
		Traceparent string `json:"traceparent"`
	}
	if json.Unmarshal(payload, &envelope) != nil {
		return ""
	}
	return envelope.Traceparent
}

func connectBroker(c config.MessagingConfig) (*messaging.Publisher, error) {
	messaging.ConfigureRelay(messaging.RelaySettings{
		Interval: time.Duration(c.OutboxRelayIntervalMs) * time.Millisecond, Batch: c.OutboxRelayBatch, MaxAttempts: c.OutboxMaxAttempts,
	})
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

type gitopsPublisher struct{ broker *messaging.Publisher }

func (p gitopsPublisher) Publish(ctx context.Context, ev gitopsreconciliation.OutboxEvent) error {
	data, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	return p.broker.PublishTraced(ctx, messaging.Event{
		ID: ev.ID, Source: "gitops-reconciliation", Type: string(ev.EventType), Subject: ev.AggregateID,
		Time: ev.OccurredAt, TenantID: ev.TenantID, Data: json.RawMessage(data),
	})
}

func gitopsEvents(broker *messaging.Publisher) gitopsreconciliation.EventPublisher {
	if broker == nil {
		return nil
	}
	return gitopsPublisher{broker: broker}
}

type sourceControlPublisher struct{ broker *messaging.Publisher }

func (p sourceControlPublisher) Publish(ctx context.Context, ev sourcecontrolintegration.OutboxEvent) error {
	return p.broker.PublishTraced(ctx, messaging.Event{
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

const (
	auditConsumerName   = "platform-audit-trail"
	auditConsumerFilter = "*.audit.*.*"
)

type auditSource struct {
	broker *messaging.Publisher
	policy messaging.RetryPolicy
}

func (s auditSource) Subscribe(ctx context.Context, handle func(context.Context, platformaudittrail.InboundEvent) error) (func(), error) {
	sub := messaging.Subscription{Durable: auditConsumerName, Filter: auditConsumerFilter, Policy: s.policy}
	return s.broker.Consume(ctx, sub, func(ctx context.Context, ev messaging.Event) error {
		data, err := json.Marshal(ev.Data)
		if err != nil {
			return fmt.Errorf("%w: %w", messaging.ErrPermanent, err)
		}
		err = handle(ctx, platformaudittrail.InboundEvent{
			Data: data, SpecVersion: ev.SpecVersion, ID: ev.ID, Source: ev.Source, Type: ev.Type, Subject: ev.Subject,
			TenantID: ev.TenantID, Traceparent: ev.Traceparent, Time: ev.Time,
		})
		var port *kernel.PortError
		if errors.As(err, &port) && port.Kind == kernel.PortErrorInvalid {
			return fmt.Errorf("%w: %w", messaging.ErrPermanent, err)
		}
		return err
	})
}

func ReplayDeadLetters(ctx context.Context, c config.MessagingConfig) (int, error) {
	broker, err := connectBroker(c)
	if err != nil || broker == nil {
		return 0, errors.Join(err, errors.New("messaging.url is required to replay dead letters"))
	}
	defer broker.Close()
	return broker.ReplayDeadLetters(ctx, c.DeadLetterSubject)
}

func auditEvents(broker *messaging.Publisher, c config.MessagingConfig) platformaudittrail.EventSource {
	if broker == nil {
		return nil
	}
	return auditSource{broker: broker, policy: messaging.RetryPolicy{
		MaxAttempts: c.MaxAttempts, InitialInterval: time.Duration(c.InitialIntervalMs) * time.Millisecond,
		Multiplier: c.BackoffMultiplier, Deadline: time.Duration(c.ProcessingDeadlineSecs) * time.Second,
		DeadLetterSubject: c.DeadLetterSubject,
	}}
}
