/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL EVENTS HANDLER (V.3 role 02, Invariant C)

 1. Role:
    - Accepts one broker audit event, already cleared by the M-02 chain, and hands it to the service.
 2. Invariants:
    - Zero inline comments below this header.
*/
package v1

import (
	"context"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
)

type Consumer interface {
	Consume(ctx context.Context, in contracts.InboundEvent) error
}

type AuditEventsHandler struct{ consumer Consumer }

func NewAuditEventsHandler(consumer Consumer) *AuditEventsHandler {
	return &AuditEventsHandler{consumer: consumer}
}

func (h *AuditEventsHandler) Handle(ctx context.Context, in contracts.InboundEvent) error {
	return instrument.Span(ctx, contracts.SpanEventsHandler, func(ctx context.Context) error {
		return h.consumer.Consume(ctx, in)
	})
}
