/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NATS JETSTREAM EVENT CONSUMER (D-06)

 1. Role:
    - Delivers stored events to one durable consumer through the M-02 ingress chain.
    - ReplayDeadLetters puts dead-lettered events back on their original subject.
 2. Invariants:
    - A message is acknowledged only after the handler succeeded or the dead-letter publish was stored.
    - ErrPermanent, or the last attempt of the retry policy, sends the message to the dead-letter subject.
    - Zero inline comments below this header.
*/
package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
)

const (
	headerDeadLetterReason = "Dead-Letter-Reason"
	headerTraceparent      = "traceparent"
	replayConsumer         = "dead-letter-replay"
)

var ErrPermanent = errors.New("event can never be processed")

type RetryPolicy struct {
	MaxAttempts       int
	InitialInterval   time.Duration
	Multiplier        float64
	Deadline          time.Duration
	DeadLetterSubject string
}

type Subscription struct {
	Durable string
	Filter  string
	Policy  RetryPolicy
}

type Handler func(ctx context.Context, ev Event) error

func (r RetryPolicy) complete() bool {
	return r.MaxAttempts > 0 && r.InitialInterval > 0 && r.Multiplier >= 1 && r.Deadline > 0 && r.DeadLetterSubject != ""
}

func (r RetryPolicy) delay(attempt uint64) time.Duration {
	return time.Duration(float64(r.InitialInterval) * math.Pow(r.Multiplier, float64(attempt-1)))
}

func (p *Publisher) Consume(ctx context.Context, sub Subscription, handle Handler) (func(), error) {
	if sub.Durable == "" || sub.Filter == "" || !sub.Policy.complete() {
		return nil, fmt.Errorf("messaging consumer requires durable, filter and a complete retry policy")
	}
	if err := errors.Join(middleware.VerifyEventChain(), p.ensureStream(ctx)); err != nil {
		return nil, fmt.Errorf("prepare consumer: %w", err)
	}
	consumer, err := p.js.CreateOrUpdateConsumer(ctx, p.cfg.Stream, jetstream.ConsumerConfig{
		Durable: sub.Durable, AckPolicy: jetstream.AckExplicitPolicy, FilterSubject: p.cfg.Subject + "." + sub.Filter,
		AckWait: sub.Policy.Deadline + sub.Policy.InitialInterval,
	})
	if err != nil {
		return nil, fmt.Errorf("create consumer: %w", err)
	}
	running, err := consumer.Consume(func(msg jetstream.Msg) { p.deliver(ctx, msg, sub, handle) })
	if err != nil {
		return nil, fmt.Errorf("start consumer: %w", err)
	}
	return running.Stop, nil
}

func invoke(ctx context.Context, data []byte, deadline time.Duration, handle Handler) error {
	var ev Event
	if err := json.Unmarshal(data, &ev); err != nil {
		return fmt.Errorf("%w: %w", ErrPermanent, err)
	}
	env := middleware.EventEnvelope{Traceparent: ev.Traceparent, SpecVersion: ev.SpecVersion, Type: ev.Type, TenantID: ev.TenantID}
	err := middleware.RunEventChain(ctx, env, deadline, func(ctx context.Context) error { return handle(ctx, ev) })
	if errors.Is(err, middleware.ErrEventRejected) {
		return fmt.Errorf("%w: %w", ErrPermanent, err)
	}
	return err
}

func (p *Publisher) deliver(ctx context.Context, msg jetstream.Msg, sub Subscription, handle Handler) {
	policy := sub.Policy
	err := invoke(ctx, msg.Data(), policy.Deadline, handle)
	if err == nil {
		logBroker("ack", msg.Ack())
		return
	}
	logBroker("handle "+msg.Subject(), err)
	attempt := uint64(1)
	if meta, metaErr := msg.Metadata(); metaErr == nil {
		attempt = meta.NumDelivered
	}
	if errors.Is(err, ErrPermanent) || attempt >= uint64(policy.MaxAttempts) {
		observability.RecordDeadLetter(sub.Durable)
		p.deadLetter(ctx, msg, policy, err)
		return
	}
	logBroker("retry", msg.NakWithDelay(policy.delay(attempt)))
}

func (p *Publisher) deadLetter(ctx context.Context, msg jetstream.Msg, policy RetryPolicy, cause error) {
	header := nats.Header{headerDeadLetterReason: []string{cause.Error()}}
	var ev Event
	if json.Unmarshal(msg.Data(), &ev) == nil && ev.Traceparent != "" {
		header.Set(headerTraceparent, ev.Traceparent)
	}
	out := &nats.Msg{Subject: policy.DeadLetterSubject, Header: header, Data: msg.Data()}
	ev.carrier = map[string]string{headerTraceparent: ev.Traceparent}
	if err := publishTraced(ctx, ev, func(ctx context.Context, _ Event) error {
		_, err := p.js.PublishMsg(ctx, out)
		return err
	}); err != nil {
		logBroker("dead-letter", err)
		logBroker("retry", msg.NakWithDelay(policy.InitialInterval))
		return
	}
	logBroker("terminate", msg.Term())
}

func logBroker(step string, err error) {
	if err != nil {
		log.Printf("messaging: %s: %v", step, err)
	}
}

func (p *Publisher) ReplayDeadLetters(ctx context.Context, deadLetterSubject string) (int, error) {
	consumer, err := p.js.CreateOrUpdateConsumer(ctx, p.cfg.Stream, jetstream.ConsumerConfig{
		Durable: replayConsumer, AckPolicy: jetstream.AckExplicitPolicy, FilterSubject: deadLetterSubject,
	})
	if err != nil {
		return 0, fmt.Errorf("create replay consumer: %w", err)
	}
	info, err := consumer.Info(ctx)
	if err != nil || info.NumPending == 0 {
		return 0, err
	}
	batch, err := consumer.Fetch(int(info.NumPending))
	if err != nil {
		return 0, fmt.Errorf("fetch dead letters: %w", err)
	}
	replayed := 0
	for msg := range batch.Messages() {
		if err = p.replay(ctx, msg); err != nil {
			return replayed, err
		}
		replayed++
	}
	return replayed, batch.Error()
}

func (p *Publisher) replay(ctx context.Context, msg jetstream.Msg) error {
	var ev Event
	if err := json.Unmarshal(msg.Data(), &ev); err != nil || ev.Type == "" {
		return fmt.Errorf("dead letter on %s has no event type: %w", msg.Subject(), errors.Join(ErrPermanent, err))
	}
	ev.carrier = map[string]string{headerTraceparent: ev.Traceparent}
	if err := publishTraced(ctx, ev, func(ctx context.Context, _ Event) error {
		_, err := p.js.Publish(ctx, p.cfg.Subject+"."+ev.Type, msg.Data())
		return err
	}); err != nil {
		return fmt.Errorf("replay %s: %w", ev.ID, err)
	}
	return msg.Ack()
}
