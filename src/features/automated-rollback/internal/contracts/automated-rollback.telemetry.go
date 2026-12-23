/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK TELEMETRY NAMES (OB v4.0 II.2, VI.2, IX.2)

1. Purpose:
   - Single home for the span, event and attribute names the outbox relay and async continuation add.
2. Invariants:
   - Names are low-cardinality templates; identifiers go into attributes, never into names.
   - No secrets, tokens, PII or raw payloads are ever attached under these keys.
   - Zero inline comments below this header.
*/

package contracts

const (
	SpanOutboxRelayRun     = "automated-rollback.lifecycle.outbox_relay.run"
	SpanOutboxPublish      = "publish automated-rollback.outbox"
	AttrEventType          = "event.type"
	AttrEventID            = "event.id"
	AttrRelayBatch         = "outbox.batch.size"
	AttrRelayRelayed       = "outbox.relayed"
	OutboxEnvelopeTraceKey = "traceparent"
	OutboxEnvelopeStateKey = "tracestate"
	EventErrorRecovered    = "error.recovered"
	EventEnvelopeUnread    = "outbox.envelope.unreadable"
	AttrOriginSpanID       = "app.error.origin_span_id"
	AttrRecoveryKind       = "recovery.kind"
)
