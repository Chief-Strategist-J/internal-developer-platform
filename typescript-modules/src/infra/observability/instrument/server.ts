/**
 * Server (Node.js) observability entrypoint implementing IF-02.
 * Uses only already-installed OpenTelemetry packages (`@opentelemetry/api`,
 * `@opentelemetry/sdk-trace-base`, `@vercel/otel`) and `node:crypto`.
 *
 * DO NOT import this file from `"use client"` / browser bundles; use `browser.ts`.
 */

import { createHmac } from "node:crypto";
import {
  SpanKind,
  SpanStatusCode,
  context as otelContext,
  propagation,
  trace,
  type Attributes,
  type Context as OtelContext,
  type Span as OtelSpan,
  type TextMapGetter,
  type TextMapSetter,
} from "@opentelemetry/api";
import type { ReadableSpan, Span as SdkSpan, SpanProcessor } from "@opentelemetry/sdk-trace-base";
import { registerOTel } from "@vercel/otel";

import {
  ATTRS,
  ENV_KEYS,
  HEADER_CANONICAL_NAMES,
  HEADERS,
  loadTelemetryConfig,
} from "./constants";
import { depthAtLeast, parseDebugTracestate, resolveActiveDepth } from "./depth";
import {
  fromExternal,
  getRecordedOriginSpanId,
  kindForHttpStatus,
  logLevelForErrorKind,
  markErrorRecorded,
  newError,
  type OriginError,
} from "./errors";
import { captureCodeLocation, codeLocationAttributes } from "./location";
import { configureLogger, emitLog } from "./logger";
import {
  configurePersonalRedactor,
  redactAttributes,
  redactOtlpJsonValue,
  redactSnapshotFields,
  redactString,
  redactUrls,
} from "./redact";
import {
  formatTraceparent,
  isValidSpanId,
  isValidTraceId,
  normalizeRouteTemplate,
} from "./trace-context";
import type {
  DebugDepth,
  DropCounters,
  ErrorKind,
  LogLevel,
  RelayResult,
  RoleSpanSpec,
  SnapshotField,
  TelemetryAttributes,
  TelemetryConfig,
} from "./types";

const serverCounters: DropCounters = {
  tracesDropped: 0,
  logsDropped: 0,
  relayErrors: 0,
};

let serverConfig: TelemetryConfig = loadTelemetryConfig({}, false);
let registered = false;

const headerRecordGetter: TextMapGetter<Record<string, string | string[] | undefined>> = {
  keys(carrier) {
    return Object.keys(carrier);
  },
  get(carrier, key) {
    const lower = key.toLowerCase();
    for (const [k, v] of Object.entries(carrier)) {
      if (k.toLowerCase() !== lower || v === undefined) {
        continue;
      }
      return Array.isArray(v) ? v.join(",") : v;
    }
    return undefined;
  },
};

const headerRecordSetter: TextMapSetter<Record<string, string>> = {
  set(carrier, key, value) {
    carrier[key] = value;
  },
};

function setupPersonalHmacRedactor(): void {
  const hmacKey = process.env[ENV_KEYS.OBS_PII_HMAC_KEY];
  if (!hmacKey || hmacKey.trim().length === 0) {
    configurePersonalRedactor(undefined);
    return;
  }
  const keyBytes = Buffer.from(hmacKey, "utf8");
  configurePersonalRedactor((raw: string) => {
    const digest = createHmac("sha256", keyBytes).update(raw, "utf8").digest("hex");
    return `hmac:${digest.slice(0, 16)}`;
  });
}

/**
 * Span processor mirroring Go `CodeLocationProcessor` in `codelocation.go`.
 * Stamps `code.function.name`, `code.file.path`, `code.line.number` when missing.
 */
class CodeLocationSpanProcessor implements SpanProcessor {
  onStart(span: SdkSpan, _parentContext: OtelContext): void {
    const existing = span.attributes[ATTRS.CODE_FUNCTION_NAME];
    if (typeof existing === "string" && existing.length > 0) {
      return;
    }
    const location = captureCodeLocation(0);
    if (!location) {
      return;
    }
    span.setAttributes(codeLocationAttributes(location));
  }

  onEnd(_span: ReadableSpan): void {
    // No per-span cleanup required in Node.
  }

  async shutdown(): Promise<void> {
    // No resources held.
  }

  async forceFlush(): Promise<void> {
    // Synchronous processor; nothing buffered.
  }
}

export interface RegisterServerTelemetryOptions {
  serviceName?: string;
  serviceVersion?: string;
  buildRevision?: string;
  propagateContextUrls?: (string | RegExp)[];
  overrides?: Partial<TelemetryConfig>;
}

/**
 * Initializes OpenTelemetry on the Next.js / Node.js server via `@vercel/otel`.
 * Safe to call once in `src/instrumentation.ts`.
 */
export function registerServerTelemetry(options: RegisterServerTelemetryOptions = {}): TelemetryConfig {
  serverConfig = loadTelemetryConfig(
    {
      ...(options.serviceName ? { serviceName: options.serviceName } : {}),
      ...(options.serviceVersion ? { serviceVersion: options.serviceVersion } : {}),
      ...(options.buildRevision ? { buildRevision: options.buildRevision } : {}),
      ...options.overrides,
    },
    false,
  );

  setupPersonalHmacRedactor();
  configureLogger({
    service: serverConfig.serviceName,
    serviceVersion: serverConfig.serviceVersion,
    buildRevision: serverConfig.buildRevision,
  });

  if (registered) {
    return serverConfig;
  }

  const backendUrl = process.env[ENV_KEYS.BACKEND_URL];
  const propagateUrls: (string | RegExp)[] = options.propagateContextUrls
    ? [...options.propagateContextUrls]
    : backendUrl
      ? [backendUrl]
      : [];

  const resourceAttrs: Attributes = {
    [ATTRS.SERVICE_VERSION]: serverConfig.serviceVersion,
    [ATTRS.DEPLOYMENT_ENVIRONMENT]: serverConfig.environment,
  };
  if (serverConfig.buildRevision) {
    resourceAttrs[ATTRS.APP_BUILD_REVISION] = serverConfig.buildRevision;
  }

  registerOTel({
    serviceName: serverConfig.serviceName,
    attributes: resourceAttrs,
    spanProcessors: ["auto", new CodeLocationSpanProcessor()],
    // WHY: Server routes call injectHeaders() inside withServerRequestSpan; auto-propagating on
    // next.config.ts rewrites overwrites the browser's incoming W3C traceparent with a new trace ID.
    ...(propagateUrls.length > 0
      ? { instrumentationConfig: { fetch: { dontPropagateContextUrls: propagateUrls } } }
      : {}),
  });

  registered = true;
  return serverConfig;
}

export function activeDepth(override?: DebugDepth): DebugDepth {
  return resolveActiveDepth(override);
}

export function activeTraceId(): string | undefined {
  const sc = trace.getActiveSpan()?.spanContext();
  return sc && isValidTraceId(sc.traceId) ? sc.traceId : undefined;
}

export function activeSpanId(): string | undefined {
  const sc = trace.getActiveSpan()?.spanContext();
  return sc && isValidSpanId(sc.spanId) ? sc.spanId : undefined;
}

function recordErrorOnSpan(span: OtelSpan, err: unknown, fallbackKind: ErrorKind = "internal"): OriginError {
  const origin = fromExternal(err, fallbackKind);
  const currentSpanId = span.spanContext().spanId;
  const existingOrigin = getRecordedOriginSpanId(origin);

  if (origin.errorKind === "not_found") {
    span.setAttributes({
      [ATTRS.ERROR_TYPE]: origin.errorKind,
      [ATTRS.APP_ERROR_ORIGIN_SPAN_ID]: existingOrigin ?? currentSpanId,
    });
    return origin;
  }

  span.setStatus({ code: SpanStatusCode.ERROR, message: redactUrls(origin.message) });

  if (existingOrigin) {
    span.setAttributes({
      [ATTRS.ERROR_TYPE]: origin.errorKind,
      [ATTRS.APP_ERROR_ORIGIN_SPAN_ID]: existingOrigin,
      [ATTRS.APP_ERROR_FINGERPRINT]: origin.fingerprint,
    });
    return origin;
  }

  const originId = markErrorRecorded(origin, currentSpanId);
  const eventAttrs: Attributes = {
    [ATTRS.EXCEPTION_TYPE]: origin.errorKind,
    [ATTRS.EXCEPTION_MESSAGE]: redactString(origin.message).value,
    [ATTRS.EXCEPTION_STACKTRACE]: redactString(origin.sanitizedStack, 4096).value,
    ...codeLocationAttributes(origin.codeLocation),
  };
  span.addEvent("exception", eventAttrs);
  span.setAttributes({
    [ATTRS.ERROR_TYPE]: origin.errorKind,
    [ATTRS.ERROR_MESSAGE]: redactString(origin.message).value,
    [ATTRS.APP_ERROR_ORIGIN_SPAN_ID]: originId,
    [ATTRS.APP_ERROR_FINGERPRINT]: origin.fingerprint,
  });
  return origin;
}

/**
 * Handles Next.js `onRequestError` without duplicating exceptions already
 * recorded at origin. Stamps normalized `http.route` and emits one OB-60 log.
 */
export function handleRequestError(
  error: unknown,
  _request: unknown,
  context: { routePath?: string; routerKind?: string; routeType?: string },
): void {
  const active = trace.getActiveSpan();
  const targetSpan =
    active ??
    trace.getTracer(serverConfig.serviceName).startSpan("portal.request.error", {
      kind: SpanKind.SERVER,
    });

  const routeTemplate = normalizeRouteTemplate(context.routePath);
  targetSpan.setAttribute(ATTRS.HTTP_ROUTE, routeTemplate);
  if (context.routerKind) {
    targetSpan.setAttribute("next.router.kind", context.routerKind);
  }
  if (context.routeType) {
    targetSpan.setAttribute("next.route.type", context.routeType);
  }

  const origin = recordErrorOnSpan(targetSpan, error, "internal");
  const sc = targetSpan.spanContext();

  emitLog(logLevelForErrorKind(origin.errorKind), `request error on ${routeTemplate}`, {
    traceId: isValidTraceId(sc.traceId) ? sc.traceId : undefined,
    spanId: isValidSpanId(sc.spanId) ? sc.spanId : undefined,
    code: origin.codeLocation,
    error: {
      type: origin.errorKind,
      fingerprint: origin.fingerprint,
      origin_span_id: origin.originSpanId ?? sc.spanId,
    },
    attributes: {
      "http.route": routeTemplate,
      "error.message": origin.message,
    },
  });

  if (!active) {
    targetSpan.end();
  }
}

export function extractContextFromHeaders(
  headers: Headers | Record<string, string | string[] | undefined>,
): OtelContext {
  if (typeof Headers !== "undefined" && headers instanceof Headers) {
    const carrier: Record<string, string> = {};
    headers.forEach((value, key) => {
      carrier[key] = value;
    });
    return propagation.extract(otelContext.active(), carrier, headerRecordGetter);
  }
  return propagation.extract(
    otelContext.active(),
    headers as Record<string, string | string[] | undefined>,
    headerRecordGetter,
  );
}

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

export interface ServerRequestSpanOptions {
  method: string;
  path: string;
  headers: Headers | Record<string, string | string[] | undefined>;
  isDebugAuthorized?: boolean;
  attributes?: TelemetryAttributes;
}

export async function withServerRequestSpan<T>(
  opts: ServerRequestSpanOptions,
  fn: (span: OtelSpan) => Promise<T> | T,
): Promise<T> {
  const extracted = extractContextFromHeaders(opts.headers);
  const route = normalizeRouteTemplate(opts.path);
  const tracestateRaw =
    typeof Headers !== "undefined" && opts.headers instanceof Headers
      ? opts.headers.get(HEADERS.TRACESTATE)
      : headerRecordGetter.get(opts.headers as Record<string, string | string[] | undefined>, HEADERS.TRACESTATE);
  const tracestate = Array.isArray(tracestateRaw) ? tracestateRaw.join(",") : tracestateRaw;

  const authorizedDepth = parseDebugTracestate(tracestate, Boolean(opts.isDebugAuthorized));
  const effectiveDepth = resolveActiveDepth(authorizedDepth);
  const loc = captureCodeLocation(0);
  const safeAttrs = redactAttributes(opts.attributes, serverConfig.maxAttrValueLen, serverConfig.maxAttrCount);

  return trace.getTracer(serverConfig.serviceName).startActiveSpan(
    `${opts.method.toUpperCase()} ${route}`,
    {
      kind: SpanKind.SERVER,
      attributes: {
        [ATTRS.HTTP_REQUEST_METHOD]: opts.method.toUpperCase(),
        [ATTRS.HTTP_ROUTE]: route,
        "debug.depth": effectiveDepth,
        ...codeLocationAttributes(loc),
        ...safeAttrs,
      },
    },
    extracted,
    async (reqSpan) => {
      try {
        let result: Awaited<T> = await fn(reqSpan);
        if (result instanceof Response) {
          const status = result.status;
          reqSpan.setAttribute(ATTRS.HTTP_RESPONSE_STATUS_CODE, status);
          if (status >= 500) {
            reqSpan.setAttribute(ATTRS.ERROR_TYPE, kindForHttpStatus(status));
            reqSpan.setStatus({ code: SpanStatusCode.ERROR });
          } else if (status >= 400) {
            reqSpan.setAttribute(ATTRS.ERROR_TYPE, kindForHttpStatus(status));
          } else {
            reqSpan.setStatus({ code: SpanStatusCode.OK });
          }
          const sc = reqSpan.spanContext();
          if (isValidTraceId(sc.traceId) && isValidSpanId(sc.spanId)) {
            const tp = formatTraceparent(sc.traceId, sc.spanId, sc.traceFlags);
            try {
              result.headers.set(HEADER_CANONICAL_NAMES.X_TRACE_ID, sc.traceId);
              result.headers.set(HEADER_CANONICAL_NAMES.X_SPAN_ID, sc.spanId);
              result.headers.set(HEADER_CANONICAL_NAMES.TRACEPARENT, tp);
            } catch {
              const cloned = new Headers(result.headers);
              cloned.set(HEADER_CANONICAL_NAMES.X_TRACE_ID, sc.traceId);
              cloned.set(HEADER_CANONICAL_NAMES.X_SPAN_ID, sc.spanId);
              cloned.set(HEADER_CANONICAL_NAMES.TRACEPARENT, tp);
              result = new Response(result.body, {
                status: result.status,
                statusText: result.statusText,
                headers: cloned,
              }) as Awaited<T>;
            }
          }
        } else {
          reqSpan.setStatus({ code: SpanStatusCode.OK });
        }
        return result;
      } catch (err) {
        recordErrorOnSpan(reqSpan, err, "internal");
        throw err;
      } finally {
        reqSpan.end();
      }
    },
  );
}

export function span<T>(
  name: string,
  fn: () => Promise<T> | T,
  attrs?: TelemetryAttributes,
  minDepth: DebugDepth = "D1",
): Promise<T> | T {
  if (!depthAtLeast(activeDepth(), minDepth)) {
    return fn();
  }
  const loc = captureCodeLocation(0);
  const safeAttrs = redactAttributes(attrs, serverConfig.maxAttrValueLen, serverConfig.maxAttrCount);

  return trace.getTracer(serverConfig.serviceName).startActiveSpan(
    name,
    {
      kind: SpanKind.INTERNAL,
      attributes: {
        ...codeLocationAttributes(loc),
        ...safeAttrs,
      },
    },
    (activeSpan) => {
      try {
        const result = fn();
        if (result instanceof Promise) {
          return result.then(
            (val) => {
              activeSpan.setStatus({ code: SpanStatusCode.OK });
              activeSpan.end();
              return val;
            },
            (err: unknown) => {
              recordErrorOnSpan(activeSpan, err, "internal");
              activeSpan.end();
              throw err;
            },
          );
        }
        activeSpan.setStatus({ code: SpanStatusCode.OK });
        activeSpan.end();
        return result;
      } catch (err) {
        recordErrorOnSpan(activeSpan, err, "internal");
        activeSpan.end();
        throw err;
      }
    },
  );
}

export function wrapRole<T>(spec: RoleSpanSpec, fn: () => Promise<T> | T): Promise<T> | T {
  const minDepth = spec.minDepth ?? "D1";
  if (!depthAtLeast(activeDepth(), minDepth)) {
    return fn();
  }
  const loc = captureCodeLocation(spec.skipFrames ?? 0);
  const safeAttrs = redactAttributes(spec.attributes, serverConfig.maxAttrValueLen, serverConfig.maxAttrCount);
  const spanName = `${spec.feature}.${spec.role}.${spec.op}`;

  return trace.getTracer(serverConfig.serviceName).startActiveSpan(
    spanName,
    {
      kind: SpanKind.INTERNAL,
      attributes: {
        [ATTRS.APP_FEATURE]: spec.feature,
        [ATTRS.APP_ROLE]: spec.role,
        ...codeLocationAttributes(loc),
        ...safeAttrs,
      },
    },
    (roleSpan) => {
      try {
        const result = fn();
        if (result instanceof Promise) {
          return result.then(
            (val) => {
              roleSpan.setStatus({ code: SpanStatusCode.OK });
              roleSpan.end();
              return val;
            },
            (err: unknown) => {
              recordErrorOnSpan(roleSpan, err, "internal");
              roleSpan.end();
              throw err;
            },
          );
        }
        roleSpan.setStatus({ code: SpanStatusCode.OK });
        roleSpan.end();
        return result;
      } catch (err) {
        recordErrorOnSpan(roleSpan, err, "internal");
        roleSpan.end();
        throw err;
      }
    },
  );
}

export function event(name: string, attrs?: TelemetryAttributes, minDepth: DebugDepth = "D2"): void {
  if (!depthAtLeast(activeDepth(), minDepth)) {
    return;
  }
  const active = trace.getActiveSpan();
  if (!active) {
    return;
  }
  const safeAttrs = redactAttributes(attrs, serverConfig.maxAttrValueLen, serverConfig.maxAttrCount);
  active.addEvent(name, safeAttrs);
}

export function snapshot(point: string, fields: readonly SnapshotField[]): void {
  if (!depthAtLeast(activeDepth(), "D3")) {
    return;
  }
  const active = trace.getActiveSpan();
  if (!active) {
    return;
  }
  const safeAttrs = redactSnapshotFields(
    fields,
    serverConfig.maxSnapshotValueLen,
    serverConfig.maxAttrCount,
  );
  active.addEvent(`snapshot.${point}`, safeAttrs);
}

/**
 * Launches a detached async task carrying the current OpenTelemetry context
 * and recording unhandled rejections on the span (OB-33).
 */
export function launch(name: string, fn: () => Promise<void> | void): void {
  const parentCtx = otelContext.active();
  const loc = captureCodeLocation(0);

  void otelContext.with(parentCtx, async () => {
    const taskSpan = trace.getTracer(serverConfig.serviceName).startSpan(name, {
      kind: SpanKind.INTERNAL,
      attributes: codeLocationAttributes(loc),
    });
    try {
      await otelContext.with(trace.setSpan(parentCtx, taskSpan), () => fn());
      taskSpan.setStatus({ code: SpanStatusCode.OK });
    } catch (err) {
      const origin = recordErrorOnSpan(taskSpan, err, "internal");
      const sc = taskSpan.spanContext();
      emitLog("ERROR", `launched task failed: ${name}`, {
        traceId: isValidTraceId(sc.traceId) ? sc.traceId : undefined,
        spanId: isValidSpanId(sc.spanId) ? sc.spanId : undefined,
        code: origin.codeLocation,
        error: {
          type: origin.errorKind,
          fingerprint: origin.fingerprint,
          origin_span_id: origin.originSpanId ?? sc.spanId,
        },
      });
    } finally {
      taskSpan.end();
    }
  });
}

export function log(
  level: LogLevel,
  message: string,
  attributes?: Record<string, unknown>,
  tenantId?: string,
): void {
  const sc = trace.getActiveSpan()?.spanContext();
  emitLog(level, message, {
    traceId: sc && isValidTraceId(sc.traceId) ? sc.traceId : undefined,
    spanId: sc && isValidSpanId(sc.spanId) ? sc.spanId : undefined,
    tenantId,
    attributes,
  });
}

export function getDropCounters(): DropCounters {
  return { ...serverCounters };
}

/** A browser must never decide which tenant a span belongs to. */
function dropBrowserTenant(value: unknown): unknown {
  if (Array.isArray(value)) {
    return value.filter((item) => item?.key !== "tenant.id").map(dropBrowserTenant);
  }
  if (value === null || typeof value !== "object") {
    return value;
  }
  return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, dropBrowserTenant(item)]));
}

/**
 * Relays a browser OTLP/HTTP JSON payload to `OTEL_EXPORTER_OTLP_ENDPOINT/v1/{signal}`.
 * Applies bounded size enforcement, JSON validation, Layer-1 redaction (plus optional
 * server-side HMAC when `OBS_PII_HMAC_KEY` is configured), and non-blocking timeout.
 * Drops and increments drop counter on failure per OB-73.
 */
export async function forwardOtlpPayload(
  signal: "traces" | "logs",
  rawBody: string,
): Promise<RelayResult> {
  const byteLength = Buffer.byteLength(rawBody, "utf8");
  if (byteLength === 0) {
    return {
      forwarded: false,
      status: 400,
      dropped: true,
      reason: "empty_body",
      dropCount: signal === "traces" ? serverCounters.tracesDropped : serverCounters.logsDropped,
    };
  }
  if (byteLength > serverConfig.maxRelayBytes) {
    if (signal === "traces") {
      serverCounters.tracesDropped++;
    } else {
      serverCounters.logsDropped++;
    }
    return {
      forwarded: false,
      status: 413,
      dropped: true,
      reason: "payload_too_large",
      dropCount: signal === "traces" ? serverCounters.tracesDropped : serverCounters.logsDropped,
    };
  }

  let parsed: unknown;
  try {
    parsed = JSON.parse(rawBody);
  } catch {
    return {
      forwarded: false,
      status: 400,
      dropped: true,
      reason: "invalid_json",
      dropCount: signal === "traces" ? serverCounters.tracesDropped : serverCounters.logsDropped,
    };
  }

  const liveConfig = loadTelemetryConfig({}, false);
  const endpoint = (process.env[ENV_KEYS.OTEL_EXPORTER_OTLP_ENDPOINT] ?? liveConfig.otlpEndpoint).replace(
    /\/+$/,
    "",
  );
  if (!endpoint) {
    if (signal === "traces") {
      serverCounters.tracesDropped++;
    } else {
      serverCounters.logsDropped++;
    }
    return {
      forwarded: false,
      status: 202,
      dropped: true,
      reason: "endpoint_unconfigured",
      dropCount: signal === "traces" ? serverCounters.tracesDropped : serverCounters.logsDropped,
    };
  }

  const redactedPayload = dropBrowserTenant(redactOtlpJsonValue(parsed));
  const targetUrl = `${endpoint}/v1/${signal}`;

  try {
    const response = await fetch(targetUrl, {
      method: "POST",
      headers: {
        "content-type": "application/json",
      },
      body: JSON.stringify(redactedPayload),
      signal: AbortSignal.timeout(liveConfig.relayTimeoutMs),
    });

    if (!response.ok) {
      serverCounters.relayErrors++;
      if (signal === "traces") {
        serverCounters.tracesDropped++;
      } else {
        serverCounters.logsDropped++;
      }
      return {
        forwarded: false,
        status: 502,
        dropped: true,
        reason: `upstream_status_${response.status}`,
        dropCount: signal === "traces" ? serverCounters.tracesDropped : serverCounters.logsDropped,
      };
    }

    return {
      forwarded: true,
      status: 202,
      dropped: false,
      dropCount: signal === "traces" ? serverCounters.tracesDropped : serverCounters.logsDropped,
    };
  } catch (err) {
    serverCounters.relayErrors++;
    if (signal === "traces") {
      serverCounters.tracesDropped++;
    } else {
      serverCounters.logsDropped++;
    }
    const reason = err instanceof Error ? err.name : "relay_network_error";
    return {
      forwarded: false,
      status: 502,
      dropped: true,
      reason,
      dropCount: signal === "traces" ? serverCounters.tracesDropped : serverCounters.logsDropped,
    };
  }
}

export { newError, fromExternal };
export type { OriginError };
