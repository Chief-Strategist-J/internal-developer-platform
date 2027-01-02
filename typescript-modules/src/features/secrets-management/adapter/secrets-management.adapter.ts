import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";

const BASE = "/api/v1/secrets";

export interface SecretModel {
  publicId: string;
  path: string;
  version: number;
  state: "active" | "revoked";
  updatedAt: string;
}

export interface SecretPage {
  items: readonly SecretModel[];
  nextCursor: string;
}

interface Payload<T> {
  data?: T;
  code?: string;
  detail?: string;
  traceId?: string;
  meta?: { page?: { nextCursor?: string; hasMore?: boolean } };
}

const PROBLEMS: Record<string, string> = {
  PRECONDITION_FAILED: "Someone else changed this secret. Reload and try again.",
  DUPLICATE_RESOURCE: "That already exists.",
  RULE_VIOLATED: "Set up the encryption key for your team first.",
  FORBIDDEN: "Only platform administrators can manage secrets."
};

export class SecretsManagementHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async list(token: string, cursor = ""): Promise<Result<SecretPage, Error>> {
    const res = await this.call<SecretModel[]>(token, cursor ? `${BASE}?cursor=${encodeURIComponent(cursor)}` : BASE);
    if (!res.success) return res;
    return ok({ items: res.data.data ?? [], nextCursor: res.data.meta?.page?.nextCursor ?? "" });
  }

  public create(token: string, path: string, value: string): Promise<Result<unknown, Error>> {
    return this.call(token, BASE, { path, value });
  }

  public putVersion(token: string, secret: SecretModel, value: string): Promise<Result<unknown, Error>> {
    return this.call(token, `${BASE}:put-version`, { publicId: secret.publicId, value }, secret.version);
  }

  public revoke(token: string, secret: SecretModel): Promise<Result<unknown, Error>> {
    return this.call(token, `${BASE}:revoke`, { publicId: secret.publicId }, secret.version);
  }

  public registerKey(token: string, keyUri: string): Promise<Result<unknown, Error>> {
    return this.call(token, `${BASE}/tenant-key`, { keyUri });
  }

  private async call<T>(token: string, path: string, body?: unknown, version?: number): Promise<Result<Payload<T>, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}${path}`, {
        method: body ? "POST" : "GET",
        headers: {
          Authorization: `Bearer ${token}`,
          ...(body ? { "Content-Type": "application/json", "Idempotency-Key": newIdempotencyKey() } : {}),
          ...(version ? { "If-Match": `"${version}"` } : {})
        },
        ...(body ? { body: JSON.stringify(body) } : {})
      });
      const payload = await response.json().catch(() => null) as Payload<T> | null;
      if (response.ok && payload) return ok(payload);
      const message = PROBLEMS[payload?.code ?? ""] ?? payload?.detail ?? `Request failed: HTTP ${response.status}`;
      return err(httpError(response.status, payload, payload?.traceId ? `${message} (trace ${payload.traceId})` : message));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
