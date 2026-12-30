import { listRows } from "../../../shared/backend-lists";
import { authHeaders } from "../../../shared/utils.live";

export class ServerDeploymentHttpAdapter {
  constructor(private readonly baseUrl: string, private readonly token: string) {}

  private async call(path: string, method = "GET", body?: object): Promise<any> {
    const headers = {
      ...authHeaders(this.token),
      ...(body ? { "Content-Type": "application/json" } : {}),
      ...(method === "POST" ? { "Idempotency-Key": crypto.randomUUID() } : {})
    };
    const response = await fetch(`${this.baseUrl}${path}`, { method, headers, body: body && JSON.stringify(body), cache: "no-store" }).catch(() => null);
    if (!response) throw new Error("The server could not be reached.");
    const json = await response.json().catch(() => null);
    if (!response.ok) throw new Error(json?.detail ?? json?.title ?? `Request failed: HTTP ${response.status}`);
    return json;
  }

  public async list<T>(path: string): Promise<T[]> {
    const json = await this.call(path);
    return (json?.data?.items ?? listRows(json)) as T[];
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

  public async remove(path: string): Promise<void> {
    await this.call(path, "DELETE");
  }
}
