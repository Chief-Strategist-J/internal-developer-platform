/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL SERVICE (V.3 role 06, OT-01)

 1. Role:
    - Record: redact, normalize/validate, classify tier, then append to the outbox in the caller transaction.
    - RelayPending: move pending outbox rows into the append-only ledger idempotently, then mark them published.
    - PruneOutbox: delete published outbox rows older than the configured retention.
 2. Invariants:
    - No env or goroutines here; the clock is injected through contracts.Runtime; the caller supplies event id and time so a retry stays one event.
    - A row that fails to relay is rolled back alone, counted, and retried after rows with fewer attempts; it never blocks the batch.
    - The kill switch makes Record fail closed and pauses relay and prune.
    - Operations emit RED metrics and the relay exports outbox lag (OT-01, D-03); errors leave as kernel.PortError wrapping the DomainError.
    - A crash between ledger insert and mark is safe: replay hits ON CONFLICT DO NOTHING.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"database/sql"
	"errors"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/domain/rules"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type AuditService struct {
	outbox   ports.AuditOutboxPort
	store    ports.AuditEventStorePort
	uow      ports.UnitOfWork
	inbox    ports.InboxPort
	settings ports.RetentionPort
	redactor *rules.Redactor
	rt       contracts.Runtime
	limits   contracts.Limits
}

func NewAuditService(outbox ports.AuditOutboxPort, store ports.AuditEventStorePort, uow ports.UnitOfWork, redactor *rules.Redactor, rt contracts.Runtime) *AuditService {
	limits := contracts.Limits{MaxPayloadBytes: contracts.DefaultMaxPayloadBytes}
	return &AuditService{outbox: outbox, store: store, uow: uow, redactor: redactor, rt: rt, limits: limits}
}

func (s *AuditService) WithLimits(limits contracts.Limits) *AuditService {
	if limits.MaxPayloadBytes <= 0 {
		limits.MaxPayloadBytes = s.limits.MaxPayloadBytes
	}
	s.limits = limits
	return s
}

func (s *AuditService) WithInbox(inbox ports.InboxPort) *AuditService {
	s.inbox = inbox
	return s
}

func portErr(err error) error {
	if err == nil {
		return nil
	}
	return contracts.ToPortError(err)
}

func (s *AuditService) observe(ctx context.Context, op string, fn func(context.Context) error) error {
	start := s.rt.Clock.Now()
	err := instrument.Span(ctx, contracts.SpanServicePrefix+op, fn)
	outcome := contracts.OutcomeSuccess
	if err != nil {
		outcome = contracts.OutcomeFailure
	}
	observability.RecordAuditOperation(op, outcome, s.rt.Clock.Now().Sub(start))
	return err
}

func traceparentOf(ctx context.Context) string {
	carrier := map[string]string{}
	instrument.InjectMap(ctx, carrier)
	return carrier[contracts.TraceparentHeader]
}

func (s *AuditService) prepare(ctx context.Context, ev contracts.AuditEvent) (contracts.AuditEvent, error) {
	data, err := ev.Data.Map()
	if err != nil {
		return ev, err
	}
	redacted, dlp := s.redact(ctx, data)
	if ev.Data, err = contracts.EventDataFromMap(redacted); err != nil {
		return ev, err
	}
	ev.Redacted = dlp
	ev.Tier = classify(ctx, ev)
	ev.Data.Category = rules.Categorize(ev)
	ev.Data.Sensitive = rules.IsSensitive(ev)
	return s.validate(ctx, ev)
}

func classify(ctx context.Context, ev contracts.AuditEvent) (tier contracts.Tier) {
	instrument.Step(ctx, contracts.SpanRulesClassifyTier, func(ctx context.Context) string {
		tier = rules.ClassifyTier(ev)
		instrument.AddEvent(ctx, contracts.EventRuleDecision, attribute.Int(contracts.AttrTier, int(tier)))
		return ""
	})
	return tier
}

func (s *AuditService) appendOutbox(ctx context.Context, tx *sql.Tx, ev contracts.AuditEvent) error {
	spec := instrument.RoleSpanSpec{Feature: contracts.FeatureName, Role: contracts.RoleOutbox, Op: contracts.OpAppend, MinDepth: instrument.D3}
	return instrument.WrapRole(ctx, spec, func(ctx context.Context) error {
		if ev.Traceparent == "" {
			ev.Traceparent = traceparentOf(ctx)
		}
		return s.outbox.Append(ctx, tx, ev)
	}, attribute.String(contracts.AttrEventID, ev.ID), attribute.String(contracts.AttrEventType, ev.Type))
}

func (s *AuditService) redact(ctx context.Context, data map[string]any) (redacted map[string]any, dlp bool) {
	spec := instrument.RoleSpanSpec{Feature: contracts.FeatureName, Role: contracts.RoleRules, Op: contracts.OpRedaction, MinDepth: instrument.D2}
	_ = instrument.WrapRole(ctx, spec, func(ctx context.Context) error {
		res := s.redactor.Redact(data)
		redacted, _ = res.Payload.(map[string]any)
		dlp = res.DLP
		instrument.AddEvent(ctx, contracts.EventRuleDecision, attribute.Bool(contracts.AttrRedacted, dlp))
		return nil
	})
	return redacted, dlp
}

func (s *AuditService) validate(ctx context.Context, ev contracts.AuditEvent) (out contracts.AuditEvent, err error) {
	spec := instrument.RoleSpanSpec{Feature: contracts.FeatureName, Role: contracts.RoleSchema, Op: contracts.OpValidate, MinDepth: instrument.D2}
	err = instrument.WrapRole(ctx, spec, func(context.Context) (vErr error) {
		out, vErr = contracts.NormalizeAndValidate(ev, s.limits.MaxPayloadBytes)
		return vErr
	}, attribute.Int(contracts.AttrTier, int(ev.Tier)))
	return out, err
}

func (s *AuditService) Record(ctx context.Context, tx *sql.Tx, ev contracts.AuditEvent) error {
	return s.observe(ctx, contracts.OpRecord, func(ctx context.Context) error {
		if s.limits.StoreDisabled {
			return portErr(contracts.ErrStoreDisabled)
		}
		prepared, err := s.prepare(ctx, ev)
		if err == nil {
			err = s.appendOutbox(ctx, tx, prepared)
		}
		if err != nil {
			return portErr(err)
		}
		instrument.AddEvent(ctx, contracts.EventOutboxAppended, attribute.String(contracts.AttrEventID, prepared.ID), attribute.String(contracts.AttrEventType, prepared.Type))
		return nil
	})
}

func (s *AuditService) relayOne(ctx context.Context, p contracts.PendingEvent) error {
	return instrument.Span(ctx, contracts.SpanRelayEvent, func(ctx context.Context) error {
		instrument.AddLink(ctx, map[string]string{contracts.TraceparentHeader: p.Traceparent})
		if p.DecodeErr != nil {
			return p.DecodeErr
		}
		return s.uow.Run(ctx, func(ctx context.Context) error {
			if _, err := s.store.Insert(ctx, p.AuditEvent); err != nil {
				return err
			}
			return s.outbox.MarkPublished(ctx, p.TenantID, p.ID)
		})
	}, attribute.String(contracts.AttrEventID, p.ID))
}

func (s *AuditService) recordLag(pending []contracts.PendingEvent) {
	now := s.rt.Clock.Now()
	oldest := now
	for _, ev := range pending {
		if ev.Time.Before(oldest) {
			oldest = ev.Time
		}
	}
	observability.SetAuditOutboxLag(now.Sub(oldest), len(pending))
}

type relayResult struct {
	relayed int
	failed  error
}

func (s *AuditService) relayBatch(ctx context.Context, limit int, res *relayResult) error {
	pending, err := s.outbox.ClaimPending(ctx, limit)
	if err != nil {
		return err
	}
	s.recordLag(pending)
	for _, p := range pending {
		rowErr := s.relayOne(ctx, p)
		if rowErr == nil {
			res.relayed++
			continue
		}
		res.failed = errors.Join(res.failed, rowErr)
		if err = s.outbox.MarkFailed(ctx, p.TenantID, p.ID); err != nil {
			return errors.Join(res.failed, err)
		}
	}
	return nil
}

func (s *AuditService) RelayPending(ctx context.Context, limit int) (int, error) {
	if s.limits.StoreDisabled {
		return 0, nil
	}
	var res relayResult
	err := s.observe(ctx, contracts.OpRelayPending, func(ctx context.Context) error {
		err := s.uow.Run(ctx, func(txCtx context.Context) error {
			return s.relayBatch(txCtx, limit, &res)
		})
		if err != nil {
			res.relayed = 0
			return portErr(err)
		}
		return portErr(res.failed)
	})
	return res.relayed, err
}

func (s *AuditService) PruneOutbox(ctx context.Context, retention contracts.Retention) (int64, error) {
	if s.limits.StoreDisabled || retention <= 0 {
		return 0, nil
	}
	var removed int64
	err := s.observe(ctx, contracts.OpPruneOutbox, func(ctx context.Context) error {
		return portErr(s.uow.Run(ctx, func(txCtx context.Context) (err error) {
			if removed, err = s.outbox.PruneOutbox(txCtx, retention); err != nil || s.inbox == nil {
				return err
			}
			_, err = s.inbox.PruneProcessed(txCtx, contracts.InboxRetention)
			return err
		}))
	})
	return removed, err
}

func (s *AuditService) ListByTenant(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.AuditEvent, error) {
	return s.List(ctx, contracts.ListQuery{TenantID: tenantID, AfterID: afterID, Limit: limit})
}

func (s *AuditService) List(ctx context.Context, q contracts.ListQuery) ([]contracts.AuditEvent, error) {
	var out []contracts.AuditEvent
	err := s.observe(ctx, contracts.OpListByTenant, func(ctx context.Context) error {
		var listErr error
		out, listErr = s.store.List(ctx, q)
		return portErr(listErr)
	})
	return out, err
}

func (s *AuditService) Consume(ctx context.Context, in contracts.InboundEvent) error {
	return s.observe(ctx, contracts.OpConsume, func(ctx context.Context) error {
		ev, err := fromInbound(ctx, in)
		if err != nil {
			return portErr(err)
		}
		return portErr(s.inbox.RunTenant(ctx, ev.TenantID, func(tx *sql.Tx) error {
			fresh, err := s.inbox.MarkProcessed(ctx, tx, in)
			if err != nil {
				return err
			}
			if !fresh {
				recordIdempotency(ctx, contracts.IdempotencyReplay)
				return nil
			}
			recordIdempotency(ctx, contracts.IdempotencyNew)
			return s.Record(ctx, tx, ev)
		}))
	})
}

func recordIdempotency(ctx context.Context, outcome string) {
	instrument.AddEvent(ctx, contracts.EventIdempotencyCheck, attribute.String(contracts.AttrIdempotencyOutcome, outcome))
}

func fromInbound(ctx context.Context, in contracts.InboundEvent) (ev contracts.AuditEvent, err error) {
	spec := instrument.RoleSpanSpec{Feature: contracts.FeatureName, Role: contracts.RoleSchema, Op: contracts.OpFromEvent, MinDepth: instrument.D2}
	err = instrument.WrapRole(ctx, spec, func(context.Context) (vErr error) {
		ev, vErr = contracts.AuditEventFromInbound(in)
		return vErr
	})
	return ev, err
}
