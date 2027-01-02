// Header injection kept apart from server.ts: the proxy needs it without loading the tracer registration.
import { context as otelContext, propagation, trace, type Context as OtelContext, type TextMapSetter } from "@opentelemetry/api";

import { formatTraceparent, isValidSpanId, isValidTraceId } from "./trace-context";
import { HEADERS, HEADER_CANONICAL_NAMES } from "./constants";

const headerRecordSetter: TextMapSetter<Record<string, string>> = {
  set(carrier, key, value) {
    carrier[key] = value;
  },
};

export function injectHeaders(
  target: Headers | Record<string, string>,
  ctx: OtelContext = otelContext.active(),
): void {
  const carrier: Record<string, string> = {};
  propagation.inject(ctx, carrier, headerRecordSetter);

  const sc = trace.getSpan(ctx)?.spanContext();
  if (sc && isValidTraceId(sc.traceId) && isValidSpanId(sc.spanId)) {
    if (!carrier[HEADERS.TRACEPARENT]) {
      carrier[HEADERS.TRACEPARENT] = formatTraceparent(sc.traceId, sc.spanId, sc.traceFlags);
    }
    carrier[HEADER_CANONICAL_NAMES.X_TRACE_ID] = sc.traceId;
    carrier[HEADER_CANONICAL_NAMES.X_SPAN_ID] = sc.spanId;
  }

  if (typeof Headers !== "undefined" && target instanceof Headers) {
    for (const [k, v] of Object.entries(carrier)) {
      target.set(k, v);
    }
    return;
  }
  const rec = target as Record<string, string>;
  for (const [k, v] of Object.entries(carrier)) {
    rec[k] = v;
  }
}
