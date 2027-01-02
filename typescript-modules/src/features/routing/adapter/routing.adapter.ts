/**
 * Routing adapter: calls the published routing contract.
 */
import { httpError } from "../../../shared/errors/problem";
import { err, ok, type Result } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";

export type RoutingCall = Readonly<{ method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE"; path: string; body?: unknown; version?: number }>;

export interface RoutingApiPort {
  call(request: RoutingCall, token: string): Promise<Result<unknown, Error>>;
}

type Envelope = { data?: unknown; detail?: string; title?: string; traceId?: string } | null;

function headersFor({ method, body, version }: RoutingCall, token: string): Record<string, string> {
  const headers: Record<string, string> = { Authorization: `Bearer ${token}` };
  if (body !== undefined) headers["Content-Type"] = method === "PATCH" ? "application/merge-patch+json" : "application/json";
  if (method === "POST" || method === "PATCH") headers["Idempotency-Key"] = newIdempotencyKey();
  if (version !== undefined) headers["If-Match"] = `"${version}"`;
  return headers;
}

export class RoutingHttpAdapter implements RoutingApiPort {
  constructor(private readonly baseUrl: string) {}

  public async call(request: RoutingCall, token: string): Promise<Result<unknown, Error>> {
    try {
      const body = request.body === undefined ? undefined : JSON.stringify(request.body);
      const answer = await fetchAllPages(`${this.baseUrl}${request.path}`, { method: request.method, headers: headersFor(request, token), body });
      const envelope = answer.body as Envelope;
      if (answer.response.status === 204) return ok(null);
      if (answer.response.ok && envelope) return ok(envelope.data);
      const trace = envelope?.traceId ? ` (trace ${envelope.traceId})` : "";
      return err(httpError(answer.response.status, envelope, `${envelope?.detail ?? envelope?.title ?? `Request failed: HTTP ${answer.response.status}`}${trace}`));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
