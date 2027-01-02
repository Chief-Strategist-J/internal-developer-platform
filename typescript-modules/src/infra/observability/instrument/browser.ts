/**
 * Browser / Client observability entrypoint implementing IF-03.
 * ZERO Node built-in imports: safe for `"use client"` / Next.js client bundles.
 *
 * Uses a pure-JS W3C span tree and bounded non-blocking batch queues exporting
 * OTLP/HTTP JSON to same-origin `/telemetry/v1/traces` and `/telemetry/v1/logs`.
 * Never holds HMAC keys; personal & secret classes are redacted/omitted in-browser.
 */

import {
  ATTRS,
  DEFAULT_LOG_RELAY_PATH,
  DEFAULT_TRACE_RELAY_PATH,
  HEADER_CANONICAL_NAMES,
  HEADERS,
  loadTelemetryConfig,
} from "./constants";
import { depthAtLeast, resolveActiveDepth, setGlobalDepth } from "./depth";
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
import { shareInFlight } from "./share-fetch";
import { configureLogger, emitLog } from "./logger";
import {
  configurePersonalRedactor,
  redactAttributes,
  redactSnapshotFields,
  redactString,
  redactUrls,
} from "./redact";
import {
  formatTraceparent,
  generateSpanId,
  generateTraceId,
  isTelemetryRelayPath,
  isValidSpanId,
  isValidTraceId,
  normalizeRouteTemplate,
  parseTraceparent,
} from "./trace-context";
import type {
  BrowserSpanRecord,
  CanonicalLogEntry,
  DebugDepth,
  DropCounters,
  ErrorKind,
  LogLevel,
  RoleSpanSpec,
  SnapshotField,
  TelemetryAttributes,
  TelemetryConfig,
} from "./types";

interface ActiveBrowserSpan {
  record: BrowserSpanRecord;
  ended: boolean;
}

const counters: DropCounters = {
  tracesDropped: 0,
  logsDropped: 0,
  relayErrors: 0,
};

let browserConfig: TelemetryConfig = loadTelemetryConfig({}, true);
let initialized = false;
let flushTimer: ReturnType<typeof setInterval> | undefined;
let rawFetchRef: typeof fetch | undefined;
let originalGlobalFetch: typeof fetch | undefined;
let fetchPatched = false;
let lastTraceId: string | undefined;

const activeSpanStack: ActiveBrowserSpan[] = [];
const traceQueue: BrowserSpanRecord[] = [];
const logQueue: CanonicalLogEntry[] = [];

function nowUnixNano(): string {
  return `${BigInt(Date.now()) * 1_000_000n}`;
}

function getRawFetch(): typeof fetch | undefined {
  if (rawFetchRef) {
    return rawFetchRef;
  }
  if (typeof globalThis.fetch === "function") {
    return globalThis.fetch.bind(globalThis);
  }
  return undefined;
}

function currentActiveSpan(): ActiveBrowserSpan | undefined {
  return activeSpanStack[activeSpanStack.length - 1];
}

function pushSpanToStack(spanObj: ActiveBrowserSpan): void {
  activeSpanStack.push(spanObj);
}

function removeSpanFromStack(spanObj: ActiveBrowserSpan): void {
  const idx = activeSpanStack.lastIndexOf(spanObj);
  if (idx >= 0) {
    activeSpanStack.splice(idx, 1);
  }
}

function enqueueSpan(record: BrowserSpanRecord): void {
  if (traceQueue.length >= browserConfig.maxQueueSize) {
    counters.tracesDropped++;
    traceQueue.shift();
  }
  traceQueue.push(record);
  if (traceQueue.length >= browserConfig.maxBatchSize) {
    void flushBrowserTelemetry(false);
  }
}

function enqueueLog(entry: CanonicalLogEntry): void {
  if (logQueue.length >= browserConfig.maxQueueSize) {
    counters.logsDropped++;
    logQueue.shift();
  }
  logQueue.push(entry);
  if (logQueue.length >= browserConfig.maxBatchSize) {
    void flushBrowserTelemetry(false);
  }
}

function toOtlpAnyValue(val: string | number | boolean): Record<string, unknown> {
  if (typeof val === "boolean") {
    return { boolValue: val };
  }
  if (typeof val === "number") {
    return Number.isInteger(val) ? { intValue: String(val) } : { doubleValue: val };
  }
  return { stringValue: val };
}

function toOtlpAttributes(attrs: TelemetryAttributes): Array<Record<string, unknown>> {
  return Object.entries(attrs).map(([key, value]) => ({
    key,
    value: toOtlpAnyValue(value),
  }));
}

function spanKindNumber(kind: BrowserSpanRecord["kind"]): number {
  switch (kind) {
    case "INTERNAL":
      return 1;
    case "SERVER":
      return 2;
    case "CLIENT":
      return 3;
    case "PRODUCER":
      return 4;
    case "CONSUMER":
      return 5;
  }
}

function statusCodeNumber(code: BrowserSpanRecord["status"]["code"]): number {
  switch (code) {
    case "OK":
      return 1;
    case "ERROR":
      return 2;
    default:
      return 0;
  }
}

function severityNumberForLevel(level: LogLevel): number {
  switch (level) {
    case "DEBUG":
      return 5;
    case "INFO":
      return 9;
    case "WARN":
      return 13;
    case "ERROR":
      return 17;
  }
}

function buildOtlpResourceAttrs(): Array<Record<string, unknown>> {
  const resource: TelemetryAttributes = {
    [ATTRS.SERVICE_NAME]: browserConfig.serviceName,
    [ATTRS.SERVICE_VERSION]: browserConfig.serviceVersion,
    [ATTRS.DEPLOYMENT_ENVIRONMENT]: browserConfig.environment,
  };
  if (browserConfig.buildRevision) {
    resource[ATTRS.APP_BUILD_REVISION] = browserConfig.buildRevision;
  }
  return toOtlpAttributes(resource);
}

function buildOtlpTracesPayload(batch: readonly BrowserSpanRecord[]): string {
  const payload = {
    resourceSpans: [
      {
        resource: {
          attributes: buildOtlpResourceAttrs(),
        },
        scopeSpans: [
          {
            scope: {
              name: browserConfig.serviceName,
              version: browserConfig.serviceVersion,
            },
            spans: batch.map((s) => ({
              traceId: s.traceId,
              spanId: s.spanId,
              ...(s.parentSpanId ? { parentSpanId: s.parentSpanId } : {}),
              ...(s.traceState ? { traceState: s.traceState } : {}),
              name: s.name,
              kind: spanKindNumber(s.kind),
              startTimeUnixNano: s.startTimeUnixNano,
              endTimeUnixNano: s.endTimeUnixNano,
              attributes: toOtlpAttributes(s.attributes),
              events: s.events.map((ev) => ({
                name: ev.name,
                timeUnixNano: ev.timeUnixNano,
                attributes: toOtlpAttributes(ev.attributes),
              })),
              status: {
                code: statusCodeNumber(s.status.code),
                ...(s.status.message ? { message: s.status.message } : {}),
              },
            })),
          },
        ],
      },
    ],
  };
  return JSON.stringify(payload);
}

function buildOtlpLogsPayload(batch: readonly CanonicalLogEntry[]): string {
  const payload = {
    resourceLogs: [
      {
        resource: {
          attributes: buildOtlpResourceAttrs(),
        },
        scopeLogs: [
          {
            scope: {
              name: browserConfig.serviceName,
              version: browserConfig.serviceVersion,
            },
            logRecords: batch.map((entry) => {
              const attrs: Record<string, unknown> = {
                ...(entry.attributes ?? {}),
                ...(entry.tenant_id ? { [ATTRS.APP_TENANT_ID]: entry.tenant_id } : {}),
                ...(entry.code?.function ? { [ATTRS.CODE_FUNCTION_NAME]: entry.code.function } : {}),
                ...(entry.code?.file ? { [ATTRS.CODE_FILE_PATH]: entry.code.file } : {}),
                ...(entry.code?.line ? { [ATTRS.CODE_LINE_NUMBER]: entry.code.line } : {}),
                ...(entry.error?.type ? { [ATTRS.ERROR_TYPE]: entry.error.type } : {}),
                ...(entry.error?.fingerprint ? { [ATTRS.APP_ERROR_FINGERPRINT]: entry.error.fingerprint } : {}),
                ...(entry.error?.origin_span_id
                  ? { [ATTRS.APP_ERROR_ORIGIN_SPAN_ID]: entry.error.origin_span_id }
                  : {}),
              };
              const safeAttrs = redactAttributes(attrs, browserConfig.maxAttrValueLen, browserConfig.maxAttrCount);
              const parsedMs = Date.parse(entry.timestamp);
              const timeNano = Number.isFinite(parsedMs)
                ? `${BigInt(parsedMs) * 1_000_000n}`
                : nowUnixNano();

              return {
                timeUnixNano: timeNano,
                severityNumber: severityNumberForLevel(entry.level),
                severityText: entry.level,
                body: { stringValue: entry.message },
                ...(entry.trace_id ? { traceId: entry.trace_id } : {}),
                ...(entry.span_id ? { spanId: entry.span_id } : {}),
                attributes: toOtlpAttributes(safeAttrs),
              };
            }),
          },
        ],
      },
    ],
  };
  return JSON.stringify(payload);
}

function sendPayload(url: string, body: string, preferBeacon: boolean, kind: "traces" | "logs"): Promise<void> {
  if (
    preferBeacon &&
    typeof navigator !== "undefined" &&
    typeof navigator.sendBeacon === "function"
  ) {
    try {
      const blob = new Blob([body], { type: "application/json" });
      const queued = navigator.sendBeacon(url, blob);
      if (queued) {
        return Promise.resolve();
      }
    } catch {
      counters.relayErrors++;
    }
  }

  const fetchImpl = getRawFetch();
  if (!fetchImpl) {
    if (kind === "traces") {
      counters.tracesDropped++;
    } else {
      counters.logsDropped++;
    }
    return Promise.resolve();
  }

  try {
    return fetchImpl(url, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body,
      keepalive: true,
    }).then(
      () => undefined,
      () => {
        counters.relayErrors++;
        if (kind === "traces") {
          counters.tracesDropped++;
        } else {
          counters.logsDropped++;
        }
      },
    );
  } catch {
    counters.relayErrors++;
    if (kind === "traces") {
      counters.tracesDropped++;
    } else {
      counters.logsDropped++;
    }
    return Promise.resolve();
  }
}

export async function flushBrowserTelemetry(preferBeacon = false): Promise<void> {
  const pending: Promise<void>[] = [];
  if (traceQueue.length > 0) {
    const batch = traceQueue.splice(0, traceQueue.length);
    const body = buildOtlpTracesPayload(batch);
    pending.push(sendPayload(browserConfig.traceRelayPath, body, preferBeacon, "traces"));
  }
  if (logQueue.length > 0) {
    const batch = logQueue.splice(0, logQueue.length);
    const body = buildOtlpLogsPayload(batch);
    pending.push(sendPayload(browserConfig.logRelayPath, body, preferBeacon, "logs"));
  }
  if (pending.length > 0) {
    await Promise.all(pending);
  }
}

function startBrowserSpan(
  name: string,
  kind: BrowserSpanRecord["kind"],
  attrs: TelemetryAttributes,
  parent?: ActiveBrowserSpan,
): ActiveBrowserSpan {
  const effectiveParent = parent ?? currentActiveSpan();
  const traceId = effectiveParent?.record.traceId ?? generateTraceId();
  const spanId = generateSpanId();
  const parentSpanId = effectiveParent?.record.spanId;
  lastTraceId = traceId;

  const safeAttrs = redactAttributes(attrs, browserConfig.maxAttrValueLen, browserConfig.maxAttrCount);
  const record: BrowserSpanRecord = {
    traceId,
    spanId,
    ...(parentSpanId ? { parentSpanId } : {}),
    name,
    kind,
    startTimeUnixNano: nowUnixNano(),
    endTimeUnixNano: nowUnixNano(),
    attributes: safeAttrs,
    events: [],
    status: { code: "UNSET" },
  };
  return { record, ended: false };
}

function endBrowserSpan(spanObj: ActiveBrowserSpan): void {
  if (spanObj.ended) {
    return;
  }
  spanObj.ended = true;
  spanObj.record.endTimeUnixNano = nowUnixNano();
  removeSpanFromStack(spanObj);
  enqueueSpan(spanObj.record);
}

function addEventToSpan(spanObj: ActiveBrowserSpan, name: string, attrs: TelemetryAttributes): void {
  if (spanObj.record.events.length >= browserConfig.maxEventCount) {
    spanObj.record.attributes[ATTRS.SNAPSHOT_TRUNCATED] = true;
    return;
  }
  spanObj.record.events.push({
    name,
    timeUnixNano: nowUnixNano(),
    attributes: redactAttributes(attrs, browserConfig.maxAttrValueLen, browserConfig.maxAttrCount),
  });
}

function recordErrorOnBrowserSpan(
  spanObj: ActiveBrowserSpan,
  err: unknown,
  fallbackKind: ErrorKind = "internal",
): OriginError {
  const origin = fromExternal(err, fallbackKind);
  const existingOrigin = getRecordedOriginSpanId(origin);

  if (origin.errorKind === "not_found") {
    spanObj.record.attributes[ATTRS.ERROR_TYPE] = origin.errorKind;
    spanObj.record.attributes[ATTRS.APP_ERROR_ORIGIN_SPAN_ID] = existingOrigin ?? spanObj.record.spanId;
    return origin;
  }

  spanObj.record.status = {
    code: "ERROR",
    message: redactUrls(origin.message),
  };

  if (existingOrigin) {
    spanObj.record.attributes[ATTRS.ERROR_TYPE] = origin.errorKind;
    spanObj.record.attributes[ATTRS.APP_ERROR_ORIGIN_SPAN_ID] = existingOrigin;
    spanObj.record.attributes[ATTRS.APP_ERROR_FINGERPRINT] = origin.fingerprint;
    return origin;
  }

  const originId = markErrorRecorded(origin, spanObj.record.spanId);
  addEventToSpan(spanObj, "exception", {
    [ATTRS.EXCEPTION_TYPE]: origin.errorKind,
    [ATTRS.EXCEPTION_MESSAGE]: redactString(origin.message).value,
    [ATTRS.EXCEPTION_STACKTRACE]: redactString(origin.sanitizedStack, 4096).value,
    ...codeLocationAttributes(origin.codeLocation),
  });
  spanObj.record.attributes[ATTRS.ERROR_TYPE] = origin.errorKind;
  spanObj.record.attributes[ATTRS.ERROR_MESSAGE] = redactString(origin.message).value;
  spanObj.record.attributes[ATTRS.APP_ERROR_ORIGIN_SPAN_ID] = originId;
  spanObj.record.attributes[ATTRS.APP_ERROR_FINGERPRINT] = origin.fingerprint;
  return origin;
}

export interface InitBrowserTelemetryOptions {
  serviceName?: string;
  serviceVersion?: string;
  buildRevision?: string;
  traceRelayPath?: string;
  logRelayPath?: string;
  defaultDepth?: DebugDepth;
  attachGlobalListeners?: boolean;
  instrumentGlobalFetch?: boolean;
}

export function initBrowserTelemetry(options: InitBrowserTelemetryOptions = {}): TelemetryConfig {
  // Never allow HMAC keys or personal redactors in browser runtime.
  configurePersonalRedactor(undefined);

  browserConfig = loadTelemetryConfig(
    {
      ...(options.serviceName ? { serviceName: options.serviceName } : {}),
      ...(options.serviceVersion ? { serviceVersion: options.serviceVersion } : {}),
      ...(options.buildRevision ? { buildRevision: options.buildRevision } : {}),
      ...(options.traceRelayPath ? { traceRelayPath: options.traceRelayPath } : {}),
      ...(options.logRelayPath ? { logRelayPath: options.logRelayPath } : {}),
      ...(options.defaultDepth ? { defaultDepth: options.defaultDepth } : {}),
    },
    true,
  );

  setGlobalDepth(browserConfig.defaultDepth);
  if (!rawFetchRef && typeof globalThis.fetch === "function") {
    originalGlobalFetch = globalThis.fetch;
    rawFetchRef = globalThis.fetch.bind(globalThis);
  }

  if (
    options.instrumentGlobalFetch !== false &&
    !fetchPatched &&
    typeof window !== "undefined" &&
    typeof globalThis.fetch === "function"
  ) {
    if (!originalGlobalFetch) {
      originalGlobalFetch = globalThis.fetch;
    }
    fetchPatched = true;
    globalThis.fetch = ((input: RequestInfo | URL, init?: RequestInit) => tracedFetch(input, init)) as typeof fetch;
  }

  configureLogger({
    service: browserConfig.serviceName,
    serviceVersion: browserConfig.serviceVersion,
    buildRevision: browserConfig.buildRevision,
    transport: (entry) => enqueueLog(entry),
  });

  if (initialized) {
    return browserConfig;
  }
  initialized = true;

  if (typeof window !== "undefined") {
    flushTimer = setInterval(() => {
      void flushBrowserTelemetry(false);
    }, browserConfig.flushIntervalMs);

    window.addEventListener("pagehide", () => {
      void flushBrowserTelemetry(true);
    });

    if (typeof document !== "undefined") {
      document.addEventListener("visibilitychange", () => {
        if (document.visibilityState === "hidden") {
          void flushBrowserTelemetry(true);
        }
      });
    }

    if (options.attachGlobalListeners !== false) {
      window.addEventListener("error", (ev: ErrorEvent) => {
        recordClientError(ev.error ?? ev.message, {
          source: "window.error",
        });
      });
      window.addEventListener("unhandledrejection", (ev: PromiseRejectionEvent) => {
        recordClientError(ev.reason, {
          source: "window.unhandledrejection",
        });
      });
    }
  }

  return browserConfig;
}

export function shutdownBrowserTelemetryForTests(): void {
  if (flushTimer) {
    clearInterval(flushTimer);
    flushTimer = undefined;
  }
  if (fetchPatched && originalGlobalFetch) {
    globalThis.fetch = originalGlobalFetch;
  }
  fetchPatched = false;
  originalGlobalFetch = undefined;
  activeSpanStack.length = 0;
  traceQueue.length = 0;
  logQueue.length = 0;
  initialized = false;
  lastTraceId = undefined;
  rawFetchRef = undefined;
  counters.tracesDropped = 0;
  counters.logsDropped = 0;
  counters.relayErrors = 0;
}

export function activeDepth(override?: DebugDepth): DebugDepth {
  return resolveActiveDepth(override);
}

export function activeTraceId(): string | undefined {
  return currentActiveSpan()?.record.traceId;
}

export function activeSpanId(): string | undefined {
  return currentActiveSpan()?.record.spanId;
}

export function getLastTraceId(): string | undefined {
  return lastTraceId;
}

export function getDropCounters(): DropCounters {
  return { ...counters };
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
  const browserSpan = startBrowserSpan(name, "INTERNAL", {
    ...codeLocationAttributes(loc),
    ...attrs,
  });
  pushSpanToStack(browserSpan);

  try {
    const result = fn();
    if (result instanceof Promise) {
      return result.then(
        (val) => {
          browserSpan.record.status = { code: "OK" };
          endBrowserSpan(browserSpan);
          return val;
        },
        (err: unknown) => {
          recordErrorOnBrowserSpan(browserSpan, err, "internal");
          endBrowserSpan(browserSpan);
          throw err;
        },
      );
    }
    browserSpan.record.status = { code: "OK" };
    endBrowserSpan(browserSpan);
    return result;
  } catch (err) {
    recordErrorOnBrowserSpan(browserSpan, err, "internal");
    endBrowserSpan(browserSpan);
    throw err;
  }
}

export function wrapRole<T>(spec: RoleSpanSpec, fn: () => Promise<T> | T): Promise<T> | T {
  const minDepth = spec.minDepth ?? "D1";
  if (!depthAtLeast(activeDepth(), minDepth)) {
    return fn();
  }
  const loc = captureCodeLocation(spec.skipFrames ?? 0);
  const browserSpan = startBrowserSpan(`${spec.feature}.${spec.role}.${spec.op}`, "INTERNAL", {
    [ATTRS.APP_FEATURE]: spec.feature,
    [ATTRS.APP_ROLE]: spec.role,
    ...codeLocationAttributes(loc),
    ...spec.attributes,
  });
  pushSpanToStack(browserSpan);

  try {
    const result = fn();
    if (result instanceof Promise) {
      return result.then(
        (val) => {
          browserSpan.record.status = { code: "OK" };
          endBrowserSpan(browserSpan);
          return val;
        },
        (err: unknown) => {
          recordErrorOnBrowserSpan(browserSpan, err, "internal");
          endBrowserSpan(browserSpan);
          throw err;
        },
      );
    }
    browserSpan.record.status = { code: "OK" };
    endBrowserSpan(browserSpan);
    return result;
  } catch (err) {
    recordErrorOnBrowserSpan(browserSpan, err, "internal");
    endBrowserSpan(browserSpan);
    throw err;
  }
}

function resolveRequestUrl(input: RequestInfo | URL): string {
  if (typeof input === "string") {
    return input;
  }
  if (input instanceof URL) {
    return input.toString();
  }
  return input.url;
}

function resolveRequestMethod(input: RequestInfo | URL, init?: RequestInit): string {
  if (init?.method) {
    return init.method.toUpperCase();
  }
  if (typeof Request !== "undefined" && input instanceof Request && input.method) {
    return input.method.toUpperCase();
  }
  return "GET";
}

function extractSafeServerAddress(rawUrl: string): string | undefined {
  try {
    const base = typeof window !== "undefined" ? window.location.origin : "http://localhost";
    const parsed = new URL(rawUrl, base);
    return parsed.hostname || undefined;
  } catch {
    return undefined;
  }
}

/**
 * Browser fetch wrapper propagating W3C `traceparent` + `tracestate` to backend,
 * capturing `X-Trace-Id` / `X-Span-Id` / `traceparent` back from response headers,
 * logging WARN on 4xx and ERROR on 5xx/network failure with identical trace/span IDs,
 * and NEVER recursively tracing `/telemetry/v1/*`.
 */
async function sendTraced(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  const fetchImpl = getRawFetch();
  if (!fetchImpl) {
    throw newError("unavailable", "fetch is not available in this runtime");
  }

  const rawUrl = resolveRequestUrl(input);
  const traceRelay = browserConfig.traceRelayPath || DEFAULT_TRACE_RELAY_PATH;
  const logRelay = browserConfig.logRelayPath || DEFAULT_LOG_RELAY_PATH;
  if (isTelemetryRelayPath(rawUrl, traceRelay, logRelay)) {
    return fetchImpl(input, init);
  }

  const method = resolveRequestMethod(input, init);
  const route = normalizeRouteTemplate(rawUrl);
  const serverAddress = extractSafeServerAddress(rawUrl);
  const loc = captureCodeLocation(0);
  const parent = currentActiveSpan();

  const clientSpan = startBrowserSpan(
    `${method} ${route}`,
    "CLIENT",
    {
      [ATTRS.HTTP_REQUEST_METHOD]: method,
      [ATTRS.URL_PATH]: route,
      ...(serverAddress ? { [ATTRS.SERVER_ADDRESS]: serverAddress } : {}),
      ...codeLocationAttributes(loc),
    },
    parent,
  );
  pushSpanToStack(clientSpan);

  const headers = new Headers(
    init?.headers ?? (typeof Request !== "undefined" && input instanceof Request ? input.headers : undefined),
  );
  const traceparent = formatTraceparent(clientSpan.record.traceId, clientSpan.record.spanId, 1);
  if (traceparent) {
    headers.set(HEADER_CANONICAL_NAMES.TRACEPARENT, traceparent);
  }
  if (!headers.has(HEADER_CANONICAL_NAMES.TRACESTATE) && clientSpan.record.traceState) {
    headers.set(HEADER_CANONICAL_NAMES.TRACESTATE, clientSpan.record.traceState);
  }

  const mergedInit: RequestInit = {
    ...init,
    headers,
  };

  try {
    const response = await fetchImpl(input, mergedInit);
    const status = response.status;
    clientSpan.record.attributes[ATTRS.HTTP_RESPONSE_STATUS_CODE] = status;

    const respTraceId = response.headers.get(HEADERS.X_TRACE_ID);
    const respSpanId = response.headers.get(HEADERS.X_SPAN_ID);
    const respTraceparent = parseTraceparent(response.headers.get(HEADERS.TRACEPARENT));

    if (isValidTraceId(respTraceId)) {
      clientSpan.record.attributes[ATTRS.APP_BACKEND_TRACE_ID] = respTraceId;
      lastTraceId = respTraceId;
    } else if (respTraceparent) {
      clientSpan.record.attributes[ATTRS.APP_BACKEND_TRACE_ID] = respTraceparent.traceId;
      lastTraceId = respTraceparent.traceId;
    }
    if (isValidSpanId(respSpanId)) {
      clientSpan.record.attributes[ATTRS.APP_BACKEND_SPAN_ID] = respSpanId;
    } else if (respTraceparent) {
      clientSpan.record.attributes[ATTRS.APP_BACKEND_SPAN_ID] = respTraceparent.spanId;
    }

    if (status >= 500) {
      const errKind = kindForHttpStatus(status);
      clientSpan.record.attributes[ATTRS.ERROR_TYPE] = errKind;
      clientSpan.record.status = { code: "ERROR", message: `HTTP ${status}` };
      emitLog("ERROR", `${method} ${route} failed with ${status}`, {
        traceId: clientSpan.record.traceId,
        spanId: clientSpan.record.spanId,
        code: loc,
        error: {
          type: errKind,
          origin_span_id: clientSpan.record.spanId,
        },
        attributes: {
          "http.request.method": method,
          "url.path": route,
          "http.response.status_code": status,
        },
      });
    } else if (status >= 400) {
      const errKind = kindForHttpStatus(status);
      clientSpan.record.attributes[ATTRS.ERROR_TYPE] = errKind;
      emitLog("WARN", `${method} ${route} returned ${status}`, {
        traceId: clientSpan.record.traceId,
        spanId: clientSpan.record.spanId,
        code: loc,
        error: {
          type: errKind,
          origin_span_id: clientSpan.record.spanId,
        },
        attributes: {
          "http.request.method": method,
          "url.path": route,
          "http.response.status_code": status,
        },
      });
    } else {
      clientSpan.record.status = { code: "OK" };
    }

    return response;
  } catch (err) {
    const wrapped = fromExternal(err, "unavailable", `${method} ${route} network error`);
    const origin = recordErrorOnBrowserSpan(clientSpan, wrapped, "unavailable");
    emitLog("ERROR", `${method} ${route} network error`, {
      traceId: clientSpan.record.traceId,
      spanId: clientSpan.record.spanId,
      code: origin.codeLocation,
      error: {
        type: origin.errorKind,
        fingerprint: origin.fingerprint,
        origin_span_id: origin.originSpanId ?? clientSpan.record.spanId,
      },
      attributes: {
        "http.request.method": method,
        "url.path": route,
        "error.message": origin.message,
      },
    });
    throw wrapped;
  } finally {
    endBrowserSpan(clientSpan);
  }
}

export function event(name: string, attrs?: TelemetryAttributes, minDepth: DebugDepth = "D2"): void {
  if (!depthAtLeast(activeDepth(), minDepth)) {
    return;
  }
  const active = currentActiveSpan();
  if (!active) {
    return;
  }
  addEventToSpan(active, name, attrs ?? {});
}

export function snapshot(point: string, fields: readonly SnapshotField[]): void {
  if (!depthAtLeast(activeDepth(), "D3")) {
    return;
  }
  const active = currentActiveSpan();
  if (!active) {
    return;
  }
  const safeAttrs = redactSnapshotFields(
    fields,
    browserConfig.maxSnapshotValueLen,
    browserConfig.maxAttrCount,
  );
  addEventToSpan(active, `snapshot.${point}`, safeAttrs);
}

export function launch(name: string, fn: () => Promise<void> | void): void {
  const parent = currentActiveSpan();
  const loc = captureCodeLocation(0);
  const taskSpan = startBrowserSpan(name, "INTERNAL", codeLocationAttributes(loc), parent);

  void (async () => {
    pushSpanToStack(taskSpan);
    try {
      await fn();
      taskSpan.record.status = { code: "OK" };
    } catch (err) {
      const origin = recordErrorOnBrowserSpan(taskSpan, err, "internal");
      emitLog("ERROR", `launched browser task failed: ${name}`, {
        traceId: taskSpan.record.traceId,
        spanId: taskSpan.record.spanId,
        code: origin.codeLocation,
        error: {
          type: origin.errorKind,
          fingerprint: origin.fingerprint,
          origin_span_id: origin.originSpanId ?? taskSpan.record.spanId,
        },
      });
    } finally {
      endBrowserSpan(taskSpan);
    }
  })();
}

export function log(
  level: LogLevel,
  message: string,
  attributes?: Record<string, unknown>,
  tenantId?: string,
): void {
  const active = currentActiveSpan();
  emitLog(level, message, {
    traceId: active?.record.traceId,
    spanId: active?.record.spanId,
    tenantId,
    attributes,
  });
}

export function recordClientError(
  err: unknown,
  context: Record<string, unknown> = {},
): OriginError {
  const active = currentActiveSpan();
  const loc = captureCodeLocation(0);
  const targetSpan =
    active ??
    startBrowserSpan("client.error", "INTERNAL", {
      ...codeLocationAttributes(loc),
      ...redactAttributes(context, browserConfig.maxAttrValueLen, browserConfig.maxAttrCount),
    });

  const origin = recordErrorOnBrowserSpan(targetSpan, err, "internal");
  emitLog(logLevelForErrorKind(origin.errorKind), "client_error_captured", {
    traceId: targetSpan.record.traceId,
    spanId: targetSpan.record.spanId,
    code: origin.codeLocation,
    error: {
      type: origin.errorKind,
      fingerprint: origin.fingerprint,
      origin_span_id: origin.originSpanId ?? targetSpan.record.spanId,
    },
    attributes: { ...context, error_message: origin.message },
  });

  if (!active) {
    endBrowserSpan(targetSpan);
  }
  return origin;
}

export function onRouterTransition(fromPath: string, toPath: string): void {
  const fromRoute = normalizeRouteTemplate(fromPath);
  const toRoute = normalizeRouteTemplate(toPath);
  const navSpan = startBrowserSpan("ui.route.transition", "INTERNAL", {
    "app.route.from": fromRoute,
    "app.route.to": toRoute,
  });
  navSpan.record.status = { code: "OK" };
  endBrowserSpan(navSpan);
}

export { newError, fromExternal };
export type { OriginError };

/** Every portal request goes through here, so the same read asked for twice at once is sent once. */
export const tracedFetch = shareInFlight((input: RequestInfo | URL, init?: RequestInit) => sendTraced(input, init));
