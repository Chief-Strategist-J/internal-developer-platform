/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RBAC AUDIT OUTBOX RELAY LIFECYCLE

 1. Role (V.3 role 16, G-11, L-04, D-03):
    - Polls unpublished rows from rbac_audit_outbox and dispatches SIEM security alerts.
    - Marks published events upon downstream acknowledgement.
 2. Invariants:
    - Managed by the composition root Lifecycle registry rather than ad-hoc goroutines in BuildServices.
    - Zero mid-function inline comments.
*/
package lifecycle

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/ports"
	"internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/recovery"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
)

const defaultAuditRelayInterval = 5 * time.Second
const defaultAuditRelayBatchSize = 50

type AuditOutboxReaderPort interface {
	ListPendingAuditEvents(ctx context.Context, limit int) ([]rbacContracts.RBACAuditEvent, error)
	MarkAuditEventPublished(ctx context.Context, id string) error
}

type AuditOutboxRelayLifecycle struct {
	outbox   AuditOutboxReaderPort
	emitter  ports.SIEMAlertEmitterPort
	interval time.Duration
	ready    atomic.Bool
	cancel   context.CancelFunc
	done     chan struct{}

	exclusive db.Exclusive
}

func (l *AuditOutboxRelayLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func NewAuditOutboxRelayLifecycle(outbox AuditOutboxReaderPort, emitter ports.SIEMAlertEmitterPort, interval time.Duration) *AuditOutboxRelayLifecycle {
	if interval <= 0 {
		interval = defaultAuditRelayInterval
	}
	return &AuditOutboxRelayLifecycle{
		outbox:   outbox,
		emitter:  emitter,
		interval: interval,
		done:     make(chan struct{}),
	}
}

func (l *AuditOutboxRelayLifecycle) Name() string {
	return "rbac.audit-outbox-relay"
}

func (l *AuditOutboxRelayLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *AuditOutboxRelayLifecycle) Stop(ctx context.Context) error {
	if l.cancel != nil {
		l.cancel()
	}
	select {
	case <-l.done:
	case <-ctx.Done():
	}
	return nil
}

func (l *AuditOutboxRelayLifecycle) Ready() bool {
	return l.ready.Load()
}

func (l *AuditOutboxRelayLifecycle) run(ctx context.Context) {
	defer close(l.done)
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	l.ready.Store(true)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.exclusive.Run(ctx, l.relayBatch)
		}
	}
}

func (l *AuditOutboxRelayLifecycle) relayBatch(ctx context.Context) {
	if l.outbox == nil || l.emitter == nil {
		return
	}
	err := instrument.LinkedRootSpan(ctx, "role-based-access-control.lifecycle.audit_relay.tick", nil, func(iterCtx context.Context) error {
		events, err := l.outbox.ListPendingAuditEvents(iterCtx, defaultAuditRelayBatchSize)
		if err != nil {
			return err
		}
		var failures []error
		for _, ev := range events {
			if emitErr := l.emitter.EmitSecurityAlert(iterCtx, ev); emitErr != nil {
				failures = append(failures, emitErr)
				continue
			}
			failures = append(failures, l.outbox.MarkAuditEventPublished(iterCtx, ev.ID))
		}
		return errors.Join(failures...)
	}, attribute.String("app.feature", "role-based-access-control"), attribute.String("app.role", "lifecycle"))
	recovery.Note(ctx, "retry_next_tick", err)
}
