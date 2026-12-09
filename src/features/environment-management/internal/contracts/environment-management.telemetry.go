/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT TELEMETRY NAMES (OB v4.0 II.2, V.1, IX.2)

1. Purpose:
   - Single home for span, event and attribute names this feature adds on top of the instrument library.
2. Invariants:
   - Names are low-cardinality templates; identifiers go into attributes, never into names.
   - No secrets, tokens, PII or raw payloads are ever attached under these keys.
   - Zero inline comments below this header.
*/

package contracts

const (
	SpanHandlerRequest   = "environment-management.handler.request"
	SpanRepositoryTx     = "environment-management.repository.tx"
	SpanDBTx             = "db.transaction environment_management"
	SpanOutboxAppend     = "environment-management.outbox.append"
	SpanOutboxRelayRun   = "environment-management.lifecycle.outbox_relay.run"
	SpanOutboxPublish    = "publish environment-management.outbox"
	EventOutboxAppended  = "outbox.appended"
	AttrDBSystem         = "db.system"
	AttrDBSystemValue    = "postgresql"
	AttrDBNamespace      = "db.namespace"
	AttrDBOperation      = "db.operation.name"
	AttrDBOperationTx    = "TRANSACTION"
	AttrTenantScope      = "app.tenant.scope"
	TenantScopePlatform  = "platform"
	TenantScopeTenant    = "tenant"
	AttrEventType        = "event.type"
	AttrEventID          = "event.id"
	AttrRelayBatch       = "outbox.batch.size"
	AttrRelayRelayed     = "outbox.relayed"
	OutboxHeaderTraceKey = "traceparent"
	OutboxHeaderStateKey = "tracestate"
)
