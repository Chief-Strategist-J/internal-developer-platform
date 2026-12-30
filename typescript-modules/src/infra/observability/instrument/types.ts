/**
 * Shared observability types aligned with Go `src/infra/observability`
 * and OB-01..OB-80 contract specifications.
 * Browser-safe: zero Node built-in imports.
 */

export type DebugDepth = "D0" | "D1" | "D2" | "D3";

export type ErrorKind =
  | "validation"
  | "rejected"
  | "denied"
  | "not_found"
  | "conflict"
  | "throttled"
  | "unavailable"
  | "credential"
  | "unknown"
  | "internal"
  | "invalid";

export type DataClass = "public" | "internal" | "personal" | "secret";

export type LogLevel = "DEBUG" | "INFO" | "WARN" | "ERROR";

export type TelemetryAttrValue = string | number | boolean;

export type TelemetryAttributes = Record<string, TelemetryAttrValue>;

export interface CodeLocation {
  function?: string;
  file?: string;
  line?: number;
}

export interface ErrorMeta {
  type?: string;
  fingerprint?: string;
  origin_span_id?: string;
}

/**
 * Exact OB-60 JSON log schema matching Go `CanonicalLogEntry`
 * in `internal-developer-platform/src/infra/observability/logger.go`.
 */
export interface CanonicalLogEntry {
  timestamp: string;
  level: LogLevel;
  service: string;
  service_version?: string;
  build_revision?: string;
  message: string;
  tenant_id?: string;
  trace_id?: string;
  span_id?: string;
  code?: CodeLocation;
  error?: ErrorMeta;
  attributes?: Record<string, unknown>;
}

export interface RoleSpanSpec {
  feature: string;
  role: string;
  op: string;
  minDepth?: DebugDepth;
  attributes?: TelemetryAttributes;
  skipFrames?: number;
}

export interface SnapshotField {
  key: string;
  value: unknown;
  dataClass: DataClass;
}

export interface SpanContextSnapshot {
  traceId: string;
  spanId: string;
  traceFlags: number;
  traceState?: string;
  isRemote?: boolean;
}

export interface TelemetryConfig {
  serviceName: string;
  serviceVersion: string;
  buildRevision: string;
  environment: string;
  defaultDepth: DebugDepth;
  otlpEndpoint: string;
  traceRelayPath: string;
  logRelayPath: string;
  relayTimeoutMs: number;
  maxRelayBytes: number;
  maxQueueSize: number;
  maxBatchSize: number;
  flushIntervalMs: number;
  maxSnapshotValueLen: number;
  maxAttrValueLen: number;
  maxAttrCount: number;
  maxEventCount: number;
}

export interface ParsedTraceparent {
  version: string;
  traceId: string;
  spanId: string;
  traceFlags: number;
  sampled: boolean;
}

export interface SpanEventRecord {
  name: string;
  timeUnixNano: string;
  attributes: TelemetryAttributes;
}

export interface BrowserSpanRecord {
  traceId: string;
  spanId: string;
  parentSpanId?: string;
  traceState?: string;
  name: string;
  kind: "INTERNAL" | "SERVER" | "CLIENT" | "PRODUCER" | "CONSUMER";
  startTimeUnixNano: string;
  endTimeUnixNano: string;
  attributes: TelemetryAttributes;
  events: SpanEventRecord[];
  status: {
    code: "UNSET" | "OK" | "ERROR";
    message?: string;
  };
}

export interface DropCounters {
  tracesDropped: number;
  logsDropped: number;
  relayErrors: number;
}

export interface RelayResult {
  forwarded: boolean;
  status: number;
  dropped: boolean;
  reason?: string;
  dropCount: number;
}
