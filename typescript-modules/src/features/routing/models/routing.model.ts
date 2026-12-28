/**
 * Routing models: form field specs, views of the published contract and pure body builders.
 */
import { ROUTING_ENDPOINTS as E } from "../../../shared/constants/routing.constants";

export type FieldType = "text" | "number" | "select" | "list" | "labels" | "group" | "rows";

export type Field = Readonly<{ name: string; label: string; type: FieldType; options?: readonly string[]; fields?: readonly Field[]; required?: boolean }>;

export type Draft = Record<string, unknown>;

export type RoutingRow = Draft & { id: string; version: number; namespace?: string; name?: string; state?: string };

const text = (name: string, label: string, required = false): Field => ({ name, label, type: "text", required });
const num = (name: string, label: string, required = false): Field => ({ name, label, type: "number", required });
const select = (name: string, label: string, options: readonly string[], required = false): Field => ({ name, label, type: "select", options, required });
const list = (name: string, label: string, required = false): Field => ({ name, label: `${label} (comma separated)`, type: "list", required });
const rows = (name: string, label: string, fields: readonly Field[]): Field => ({ name, label, type: "rows", fields });
const group = (name: string, label: string, fields: readonly Field[]): Field => ({ name, label, type: "group", fields });

const PROTOCOLS = ["HTTP", "HTTPS", "TLS", "TCP", "GRPC", "HTTP2"];
const ALGORITHMS = ["ROUND_ROBIN", "LEAST_REQUEST", "RANDOM", "PASSTHROUGH"];
const RETRY_CONDITIONS = "connect-failure, refused-stream, reset, unavailable, cancelled, retriable-status-codes, gateway-error, 5xx, retriable-4xx, deadline-exceeded, resource-exhausted";

const OUTLIER = group("outlier", "Outlier detection", [
  num("consecutiveErrors", "Consecutive errors"), num("intervalMs", "Interval (ms)"), num("baseEjectionMs", "Base ejection (ms)"), num("maxEjectionPercent", "Max ejected (%)")
]);

export const SUBSETS = rows("subsets", "Subsets", [text("name", "Subset name", true), { name: "labels", label: "Labels (key=value, comma separated)", type: "labels", required: true }]);
export const CONNECTION_FIELDS: readonly Field[] = [select("lbAlgorithm", "Load balancing", ALGORITHMS), num("maxConnections", "Max connections"), OUTLIER];

export const ROUTE_FIELDS: readonly Field[] = [
  text("name", "Route name"),
  rows("matches", "Matches", [select("kind", "Match on", ["URI_PREFIX", "HOST", "METHOD", "HEADER"], true), text("key", "Header name"), text("value", "Value", true)]),
  rows("destinations", "Destinations (weights sum to 100)", [text("host", "Service host", true), num("port", "Port"), text("subset", "Subset"), num("weight", "Weight", true)])
];

export const TIMEOUT_FIELDS: readonly Field[] = [num("timeoutMs", "Timeout (ms)", true)];
export const RETRY_FIELDS: readonly Field[] = [num("attempts", "Attempts (0 disables retries)", true), num("perTryTimeoutMs", "Per try timeout (ms)"), list("retryOn", `Retry on: ${RETRY_CONDITIONS}`)];
export const BALANCING_FIELDS: readonly Field[] = [select("lbAlgorithm", "Load balancing", ALGORITHMS, true)];
export const BREAKER_FIELDS: readonly Field[] = [num("maxConnections", "Max connections"), num("maxPendingRequests", "Max pending requests"), num("maxRequestsPerConnection", "Max requests per connection"), OUTLIER];
export const POLICY_FIELDS: readonly Field[] = [
  text("clusterId", "Cluster ID", true), text("namespace", "Namespace", true), text("host", "Service host", true),
  num("timeoutMs", "Timeout (ms)"), group("retries", "Retries", RETRY_FIELDS), select("lbAlgorithm", "Load balancing", ALGORITHMS), group("circuitBreaker", "Circuit breaker", BREAKER_FIELDS)
];

export const PLATFORM_FIELDS: readonly Field[] = [num("applyLeaseSeconds", "Apply lease (seconds)"), text("egressGatewaySelector", "Egress gateway selector (key=value)")];
export const HOST_FIELDS: readonly Field[] = [text("host", "Git host name", true)];

export const DELIVERY_FIELDS: readonly Field[] = [
  text("gitRepositoryUrl", "GitOps repository URL (https)", true), text("gitRef", "Branch", true), text("manifestPath", "Manifest path", true),
  text("argoApplicationName", "Argo CD application", true), num("changeExpirySeconds", "Change expiry (seconds)", true),
  num("syncTimeoutSeconds", "Sync timeout (seconds)", true), num("verifyTimeoutSeconds", "Verification window (seconds)", true),
  num("maxErrorRatio", "Max error ratio (0 to 1)", true), num("maxP99LatencyMs", "Max P99 latency (ms)", true)
];

const HEAD: readonly Field[] = [text("environment", "Environment", true), text("namespace", "Namespace", true), text("name", "Name", true)];

const SERVERS = rows("servers", "Servers", [
  num("port", "Port", true), select("protocol", "Protocol", PROTOCOLS, true), list("hosts", "Hosts", true),
  select("tlsMode", "TLS mode", ["SIMPLE", "MUTUAL", "PASSTHROUGH"]), text("tlsSecretName", "TLS secret name")
]);

export type Kind = Readonly<{ label: string; collection: string; item: string; validate?: string; fields: readonly Field[]; editable: readonly string[] }>;

export const KINDS: readonly Kind[] = [
  { label: "Gateways", collection: E.gateways, item: E.gatewayByID, validate: E.gatewayValidate, fields: [...HEAD, SERVERS], editable: ["servers"] },
  {
    label: "Virtual services", collection: E.virtualServices, item: E.virtualServiceByID, validate: E.virtualServiceValidate,
    fields: [...HEAD, list("hosts", "Hosts", true), list("gatewayIds", "Gateway IDs"), rows("routes", "Routes", ROUTE_FIELDS)], editable: ["hosts", "gatewayIds"]
  },
  {
    label: "Destination rules", collection: E.destinationRules, item: E.destinationRuleByID, validate: E.destinationRuleValidate,
    fields: [...HEAD, text("host", "Service host", true), SUBSETS, group("trafficPolicy", "Traffic policy", CONNECTION_FIELDS)], editable: ["host"]
  },
  {
    label: "Service entries", collection: E.serviceEntrys, item: E.serviceEntryByID, validate: E.serviceEntryValidate,
    fields: [
      ...HEAD, list("hosts", "Hosts", true), select("location", "Location", ["MESH_EXTERNAL", "MESH_INTERNAL"], true), select("resolution", "Resolution", ["NONE", "STATIC", "DNS"], true),
      rows("ports", "Ports", [num("number", "Port", true), text("name", "Port name", true), select("protocol", "Protocol", PROTOCOLS, true)]),
      rows("endpoints", "Endpoints", [text("address", "Address", true), num("port", "Port")])
    ],
    editable: ["hosts", "location", "resolution", "ports", "endpoints"]
  },
  {
    label: "Egress gateways", collection: E.egressGateways, item: E.egressGatewayByID,
    fields: [...HEAD, rows("servers", "Servers", [num("port", "Port", true), select("protocol", "Protocol", PROTOCOLS, true)]), list("hosts", "Hosts", true)], editable: ["servers", "hosts"]
  }
];

export type Ids = Readonly<{ clusterId?: string; id?: string; routeId?: string; appId?: string; host?: string }>;

export function routingUrl(template: string, ids: Ids, query: Record<string, string> = {}): string {
  const path = template.replace(/\{(\w+)\}/g, (_, key: string) => encodeURIComponent((ids as Record<string, string>)[key] ?? ""));
  const search = new URLSearchParams(Object.entries(query).filter(([, value]) => value)).toString();
  return search ? `${path}?${search}` : path;
}

function labelsOf(value: string): Record<string, string> {
  return Object.fromEntries(value.split(",").map((s) => s.split("=").map((part) => part.trim())).filter((pair) => pair[0]));
}

function cleanValue(field: Field, value: unknown): unknown {
  if (value === undefined || value === null || value === "") return undefined;
  if (field.type === "number") return Number(value);
  if (field.type === "list") {
    const items = String(value).split(",").map((s) => s.trim()).filter(Boolean);
    return items.length ? items : undefined;
  }
  if (field.type === "labels") return labelsOf(String(value));
  if (field.type === "rows") return (value as Draft[]).map((row) => toBody(field.fields!, row));
  if (field.type === "group") {
    const nested = toBody(field.fields!, value as Draft);
    return Object.keys(nested).length ? nested : undefined;
  }
  return value;
}

/** Form draft to request body: only declared fields, empty ones left out so the backend never gets an invented value. */
export function toBody(fields: readonly Field[], draft: Draft): Draft {
  return Object.fromEntries(fields.map((f) => [f.name, cleanValue(f, draft[f.name])]).filter(([, value]) => value !== undefined));
}

function draftValue(field: Field, value: unknown): unknown {
  if (value === undefined || value === null) return undefined;
  if (field.type === "list") return (value as string[]).join(", ");
  if (field.type === "labels") return Object.entries(value as Record<string, string>).map(([k, v]) => `${k}=${v}`).join(", ");
  if (field.type === "rows") return (value as Draft[]).map((row) => toDraft(field.fields!, row));
  if (field.type === "group") return toDraft(field.fields!, value as Draft);
  return value;
}

export function toDraft(fields: readonly Field[], source: Draft): Draft {
  return Object.fromEntries(fields.map((f) => [f.name, draftValue(f, source[f.name])]).filter(([, value]) => value !== undefined));
}
