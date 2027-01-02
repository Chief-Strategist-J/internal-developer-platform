/**
 * Mesh adapter: calls the published mesh and mesh observability contracts.
 */
import { FieldProblem, fieldErrorsOf, parseProblemPayload } from "../../../shared/errors/problem";
import { err, ok, type Result } from "../../../shared/client-kernel/index";
import { fetchAllPages } from "../../../shared/utils.pages";
import { newIdempotencyKey } from "../../../shared/utils.keys";

export interface MeshApiPort {
  read(path: string, token: string): Promise<Result<unknown, Error>>;
  post(path: string, token: string, body?: unknown, idempotent?: boolean): Promise<Result<unknown, Error>>;
  put(path: string, token: string, body: unknown): Promise<Result<unknown, Error>>;
}

type Envelope = { data?: unknown; detail?: string; title?: string; traceId?: string } | null;

function outcome(response: Response, body: Envelope): Result<unknown, Error> {
  if (response.ok && body) return ok(body.data);
  const trace = body?.traceId ? ` (trace ${body.traceId})` : "";
  const failed = new FieldProblem(`${body?.detail ?? body?.title ?? `Request failed: HTTP ${response.status}`}${trace}`, fieldErrorsOf(body));
  return err(Object.assign(failed, { problem: parseProblemPayload(response.status, body, failed.message) }));
}

export class MeshHttpAdapter implements MeshApiPort {
  constructor(private readonly baseUrl: string) {}

  public async read(path: string, token: string): Promise<Result<unknown, Error>> {
    try {
      const headers = { Authorization: `Bearer ${token}` };
      const { response, body } = await fetchAllPages(`${this.baseUrl}${path}`, { headers });
      return outcome(response, body);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public post(path: string, token: string, body?: unknown, idempotent = false): Promise<Result<unknown, Error>> {
    return this.send("POST", path, token, body, idempotent);
  }

  public put(path: string, token: string, body: unknown): Promise<Result<unknown, Error>> {
    return this.send("PUT", path, token, body, false);
  }

  private async send(method: string, path: string, token: string, body: unknown, idempotent: boolean): Promise<Result<unknown, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}${path}`, {
        method,
        headers: {
          Authorization: `Bearer ${token}`,
          ...(body ? { "Content-Type": "application/json" } : {}),
          ...(idempotent ? { "Idempotency-Key": newIdempotencyKey() } : {})
        },
        body: body ? JSON.stringify(body) : undefined
      });
      return outcome(response, await response.json().catch(() => null));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
