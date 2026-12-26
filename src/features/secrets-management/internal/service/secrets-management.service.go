/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT SERVICE (V.3 role 06, OT-01, DM-102, P0-01)

 1. Role:
    - Orchestrates validate, decide, seal/open and persist; every state change appends its audit event in the same unit of work.
 2. Invariants:
    - KMS calls happen outside database transactions; the write transaction re-checks state under a row lock.
    - Plaintext is returned only after the access event has committed (fail closed).
    - Ids and clock are injected; no env, time package or goroutines. Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/domain/machines"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

type Deps struct {
	Repo      ports.Repository
	Keys      ports.KeyWrap
	Publisher ports.EventPublisher
	Databases ports.DatabaseProvisioner
	Runtime   contracts.Runtime
	Config    contracts.Config
}

type SecretsService struct {
	repo      ports.Repository
	keys      ports.KeyWrap
	publisher ports.EventPublisher
	databases ports.DatabaseProvisioner
	rt        contracts.Runtime
	cfg       contracts.Config
}

func NewSecretsService(d Deps) *SecretsService {
	return &SecretsService{repo: d.Repo, keys: d.Keys, publisher: d.Publisher, databases: d.Databases, rt: d.Runtime, cfg: d.Config.WithDefaults()}
}

func (s *SecretsService) observe(ctx context.Context, op string, fn func(context.Context) error) error {
	return contracts.ToPortError(instrument.HelperSpan(ctx, contracts.SpanServicePrefix+op, func(ctx context.Context) error {
		err := fn(ctx)
		return instrument.Originate(contracts.ErrorType(err), err)
	}))
}

func decide(ctx context.Context, table string, rule func() error) error {
	return instrument.HelperSpan(ctx, contracts.SpanRulesPrefix+table, func(ctx context.Context) error {
		err := rule()
		decision, ruleID := "allow", ""
		if err != nil {
			decision, ruleID = "deny", contracts.ErrorCode(err)
		}
		instrument.AddEvent(ctx, "rule.decision", attribute.String("rule.table", table), attribute.String("rule.id", ruleID), attribute.String("decision", decision))
		return instrument.Originate(contracts.ErrorType(err), err)
	})
}

func transitionLease(ctx context.Context, from, to string) (state string, err error) {
	err = instrument.HelperSpan(ctx, contracts.SpanMachinePrefix+"lease_transition", func(ctx context.Context) (e error) {
		state, e = machines.TransitionLease(from, to)
		instrument.AddEvent(ctx, "state.transition", attribute.String("from", from), attribute.String("to", to), attribute.Bool("guard.passed", e == nil))
		return instrument.Originate(contracts.ErrorType(e), e)
	})
	return state, err
}

func recovered(ctx context.Context, err error, kind string) {
	var marked interface{ OriginSpanID() string }
	origin := ""
	if errors.As(err, &marked) {
		origin = marked.OriginSpanID()
	}
	instrument.AddEvent(ctx, "error.recovered", attribute.String("origin.span_id", origin), attribute.String("recovery.kind", kind))
}

type auditRecord struct {
	eventType     string
	tenantID      string
	aggregateType string
	aggregateID   string
	payload       contracts.AuditPayload
}

func secretRecord(eventType string, secret contracts.Secret, actor string) auditRecord {
	return auditRecord{
		eventType: eventType, tenantID: secret.TenantID,
		aggregateType: contracts.AggregateSecret, aggregateID: secret.ID,
		payload: contracts.AuditPayload{Actor: actor, Path: secret.Path, Version: secret.CurrentVersion, Outcome: contracts.OutcomeSuccess},
	}
}

func (s *SecretsService) audit(ctx context.Context, r auditRecord) error {
	return instrument.HelperSpan(ctx, contracts.SpanOutboxAppend, func(ctx context.Context) error {
		id, err := s.rt.IDs.NewID()
		if err != nil {
			return instrument.Originate(contracts.ErrorType(err), err)
		}
		carrier := map[string]string{}
		instrument.InjectMap(ctx, carrier)
		err = s.repo.AppendEvent(ctx, contracts.OutboxEvent{
			ID: id, TenantID: r.tenantID, AggregateType: r.aggregateType, AggregateID: r.aggregateID,
			Type: r.eventType, Payload: r.payload, OccurredAt: s.rt.Clock.Now(),
			Headers: contracts.EventHeaders{SchemaVersion: contracts.SchemaVersion, Traceparent: carrier[contracts.TraceparentHeader]},
		})
		if err == nil {
			instrument.AddEvent(ctx, "outbox.appended", attribute.String("event.type", r.eventType), attribute.String("event.id", id))
		}
		return err
	})
}
