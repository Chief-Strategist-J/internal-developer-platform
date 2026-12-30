/**
 * Canonical OB-60 JSON logger.
 * - Node.js: emits single-line JSON to stdout for the existing `otel-agent`
 *   filelog DaemonSet to collect into Loki.
 * - Browser: forwards canonical entries to the registered transport (wired by
 *   `browser.ts` to ship OTLP/HTTP JSON records to `/telemetry/v1/logs`).
 * Browser-safe: zero Node built-in imports.
 */

import { loadTelemetryConfig } from "./constants";
import { redactAttributes, redactString } from "./redact";
import type { CanonicalLogEntry, CodeLocation, ErrorMeta, LogLevel } from "./types";

export interface LogOptions {
  traceId?: string;
  spanId?: string;
  tenantId?: string;
  service?: string;
  serviceVersion?: string;
  buildRevision?: string;
  code?: CodeLocation;
  error?: ErrorMeta;
  attributes?: Record<string, unknown>;
}

export type BrowserLogTransport = (entry: CanonicalLogEntry) => void;

let registeredTransport: BrowserLogTransport | undefined;
let loggerDefaults = {
  service: "",
  serviceVersion: "",
  buildRevision: "",
};

function isNodeStdoutAvailable(): boolean {
  return (
    typeof process !== "undefined" &&
    typeof process.stdout !== "undefined" &&
    typeof process.stdout.write === "function"
  );
}

export function configureLogger(config: {
  service?: string;
  serviceVersion?: string;
  buildRevision?: string;
  transport?: BrowserLogTransport;
}): void {
  if (config.service !== undefined) {
    loggerDefaults.service = config.service;
  }
  if (config.serviceVersion !== undefined) {
    loggerDefaults.serviceVersion = config.serviceVersion;
  }
  if (config.buildRevision !== undefined) {
    loggerDefaults.buildRevision = config.buildRevision;
  }
  if (config.transport !== undefined) {
    registeredTransport = config.transport;
  }
}

export function resetLoggerTransport(): void {
  registeredTransport = undefined;
}

export function buildCanonicalLogEntry(
  level: LogLevel,
  message: string,
  options: LogOptions = {},
): CanonicalLogEntry {
  const isBrowser = !isNodeStdoutAvailable();
  const cfg = loadTelemetryConfig({}, isBrowser);

  const service = options.service || loggerDefaults.service || cfg.serviceName;
  const serviceVersion = options.serviceVersion || loggerDefaults.serviceVersion || cfg.serviceVersion;
  const buildRevision = options.buildRevision || loggerDefaults.buildRevision || cfg.buildRevision;

  const entry: CanonicalLogEntry = {
    timestamp: new Date().toISOString(),
    level,
    service,
    message: redactString(message).value,
  };

  if (serviceVersion) {
    entry.service_version = serviceVersion;
  }
  if (buildRevision) {
    entry.build_revision = buildRevision;
  }
  if (options.tenantId) {
    entry.tenant_id = options.tenantId;
  }
  if (options.traceId) {
    entry.trace_id = options.traceId;
  }
  if (options.spanId) {
    entry.span_id = options.spanId;
  }
  if (options.code && (options.code.function || options.code.file || options.code.line)) {
    entry.code = {
      ...(options.code.function ? { function: options.code.function } : {}),
      ...(options.code.file ? { file: options.code.file } : {}),
      ...(typeof options.code.line === "number" && options.code.line > 0 ? { line: options.code.line } : {}),
    };
  }
  if (options.error && (options.error.type || options.error.fingerprint || options.error.origin_span_id)) {
    entry.error = {
      ...(options.error.type ? { type: options.error.type } : {}),
      ...(options.error.fingerprint ? { fingerprint: options.error.fingerprint } : {}),
      ...(options.error.origin_span_id ? { origin_span_id: options.error.origin_span_id } : {}),
    };
  }
  if (options.attributes && Object.keys(options.attributes).length > 0) {
    const safeAttrs = redactAttributes(options.attributes, cfg.maxAttrValueLen, cfg.maxAttrCount);
    if (Object.keys(safeAttrs).length > 0) {
      entry.attributes = safeAttrs;
    }
  }

  return entry;
}

/**
 * Emits a canonical OB-60 log entry without throwing or blocking request flow.
 */
export function emitLog(
  level: LogLevel,
  message: string,
  options: LogOptions = {},
): CanonicalLogEntry {
  const entry = buildCanonicalLogEntry(level, message, options);

  if (registeredTransport) {
    try {
      registeredTransport(entry);
    } catch {
      // OB-73: telemetry must never break application execution.
    }
    return entry;
  }

  if (isNodeStdoutAvailable()) {
    try {
      process.stdout.write(`${JSON.stringify(entry)}\n`);
    } catch {
      // OB-73: stdout write failure must never throw into request handlers.
    }
  }

  return entry;
}
