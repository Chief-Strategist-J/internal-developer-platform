/**
 * Isomorphic barrel export for the observability instrumentation library.
 * Intentionally excludes `server.ts` so importing this barrel from client
 * components never pulls Node built-ins or `@vercel/otel` into browser bundles.
 *
 * - Server / Next.js Route Handlers: import from `./server`
 * - Browser / `"use client"` components: import from `./browser`
 */

export * from "./types";
export {
  ALLOWED_HEADERS,
  ATTRS,
  DEFAULTS,
  DEFAULT_LOG_RELAY_PATH,
  DEFAULT_TRACE_RELAY_PATH,
  ENV_KEYS,
  HEADERS,
  HEADER_CANONICAL_NAMES,
  REPO_MODULE_PREFIX,
  loadTelemetryConfig,
} from "./constants";
export {
  depthAtLeast,
  getGlobalDepth,
  isValidDepth,
  maxDepth,
  parseDebugDepth,
  parseDebugTracestate,
  resolveActiveDepth,
  setGlobalDepth,
} from "./depth";
export {
  OriginError,
  computeFingerprint,
  errorFingerprintOf,
  errorKindOf,
  fromExternal,
  getRecordedOriginSpanId,
  kindForHttpStatus,
  logLevelForErrorKind,
  markErrorRecorded,
  newError,
  normalizeErrorKind,
  sha256Hex,
} from "./errors";
export {
  captureCodeLocation,
  codeLocationAttributes,
  extractLocationFromStack,
  parseStackFrame,
  sanitizeStackPaths,
  toRepoRelativePath,
  type ParsedFrame,
} from "./location";
export {
  buildCanonicalLogEntry,
  configureLogger,
  emitLog,
  resetLoggerTransport,
  type BrowserLogTransport,
  type LogOptions,
} from "./logger";
export {
  isSensitiveKey,
  redactAttributes,
  redactOtlpJsonValue,
  redactSnapshotFields,
  redactSnapshotValue,
  redactString,
  redactUrls,
  sanitizeAttributeValue,
  sanitizeHeaderMap,
} from "./redact";
export {
  formatTraceparent,
  generateSpanId,
  generateTraceId,
  isTelemetryRelayPath,
  isValidSpanId,
  isValidTraceId,
  normalizeRouteTemplate,
  parseTraceparent,
} from "./trace-context";
