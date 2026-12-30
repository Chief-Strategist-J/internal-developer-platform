import { listRows } from "../../../shared/backend-lists";
import { keyForAttempt } from "../../../shared/utils.keys";
import { authHeaders } from "../../../shared/utils.live";
import type { Page } from "../models/server-deployment.model";

export class ServerDeploymentHttpAdapter {
  private readonly attempts = new Map<string, string>();

  constructor(private readonly baseUrl: string, private readonly token: string) {}

  private async call(path: string, method = "GET", body?: object): Promise<any> {
    const attempt = method === "POST" || method === "PATCH" ? `${method} ${path} ${JSON.stringify(body)}` : "";
    const headers = {
      ...authHeaders(this.token),
      ...(body ? { "Content-Type": "application/json" } : {}),
      ...(attempt ? { "Idempotency-Key": keyForAttempt(this.attempts, attempt) } : {})
    };
    const response = await fetch(`${this.baseUrl}${path}`, { method, headers, body: body && JSON.stringify(body), cache: "no-store" }).catch(() => null);
    if (!response) throw new Error("The server could not be reached.");
    const json = await response.json().catch(() => null);
    // A 5xx or a lost response leaves the outcome unknown, so a retry keeps its key.
    if (response.status < 500) this.attempts.delete(attempt);
    if (!response.ok) throw new Error(`${json?.detail ?? json?.title ?? `Request failed: HTTP ${response.status}`}${json?.traceId ? ` (trace ${json.traceId})` : ""}`);
    return json;
  }

  public async list<T>(path: string): Promise<T[]> {
    const json = await this.call(path);
    return (json?.data?.items ?? listRows(json)) as T[];
  }

  public async page<T>(path: string): Promise<Page<T>> {
    const json = await this.call(path);
    return { items: (json?.data?.items ?? listRows(json)) as T[], truncated: json?.data?.truncated === true };
  }

  public async read<T>(path: string): Promise<T> {
    return (await this.call(path))?.data as T;
  }

  public async post<T>(path: string, body?: object): Promise<T> {
    return (await this.call(path, "POST", body ?? {}))?.data as T;
  }

  public async patch<T>(path: string, body: object): Promise<T> {
    return (await this.call(path, "PATCH", body))?.data as T;
  }

  public async put<T>(path: string, body: object): Promise<T> {
    return (await this.call(path, "PUT", body))?.data as T;
  }

  public async remove(path: string): Promise<void> {
    await this.call(path, "DELETE");
  }
}
