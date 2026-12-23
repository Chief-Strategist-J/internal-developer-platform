/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE TRACE-CONTEXT HELPERS (V.3 role 11, OB v4.0 VI.2)

1. Purpose:
   - Stamps the active W3C trace context onto an outbox row at write time and decodes it back at relay time,
     and names the repository transaction attributes shared by both repository adapters.
2. Invariants:
   - A context already carried on the event is never overwritten; malformed stored context decodes to nil.
   - Only traceparent/tracestate are stored, never business payload.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"encoding/json"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
)

func stampTrace(ctx context.Context, existing map[string]string) map[string]string {
	if len(existing) > 0 {
		return existing
	}
	carrier := map[string]string{}
	instrument.InjectMap(ctx, carrier)
	return carrier
}

func decodeTrace(raw string) map[string]string {
	out := map[string]string{}
	if json.Unmarshal([]byte(raw), &out) != nil {
		return nil
	}
	return out
}

func repositoryTxAttrs(span string) []attribute.KeyValue {
	op, _, _ := strings.Cut(strings.TrimPrefix(span, contracts.SpanDBPrefix), " ")
	return []attribute.KeyValue{
		attribute.String(contracts.AttrDBSystem, contracts.AttrDBSystemValue),
		attribute.String(contracts.AttrDBNamespace, contracts.AttrDBNamespaceValue),
		attribute.String(contracts.AttrDBOperation, strings.ToUpper(op)),
	}
}
