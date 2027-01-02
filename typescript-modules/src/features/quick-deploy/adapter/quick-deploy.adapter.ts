import { err, ok, type Result } from "../../../shared/client-kernel/index";
import { listRows } from "../../../shared/backend-lists";
import { httpError } from "../../../shared/errors/problem";
import { authHeaders } from "../../../shared/utils.live";
import { fetchAllPages } from "../../../shared/utils.pages";

/** status 0 means no response arrived, so a write may or may not have happened. */
export type ApiError = Error & { status: number };

const failure = (status: number, body: any): Result<never, ApiError> => {
  const message = body?.detail ?? body?.title ?? body?.error ?? (status ? `Request failed: HTTP ${status}` : "The server could not be reached.");
  const text = body?.traceId ? `${message} (trace ${body.traceId})` : message;
  return err(status ? httpError(status, body, text) : Object.assign(new Error(text), { status }));
};

export class QuickDeployHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  private async call(token: string, path: string, init: RequestInit = {}, everyPage = false): Promise<Result<any, ApiError>> {
    const url = `${this.baseUrl}${path}`;
    const request = { ...init, cache: "no-store" as const, headers: { ...authHeaders(token), ...(init.body ? { "Content-Type": "application/json" } : {}), ...init.headers } };
    try {
      if (everyPage) {
        const { response, body } = await fetchAllPages(url, request);
        return response.ok ? ok(body) : failure(response.status, body);
      }
      const response = await fetch(url, request);
      const body = await response.json().catch(() => null);
      return response.ok ? ok(body) : failure(response.status, body);
    } catch {
      return failure(0, null);
    }
  }

  public async list<T>(token: string, path: string, everyPage = true): Promise<Result<T[], ApiError>> {
    const res = await this.call(token, path, {}, everyPage);
    return res.success ? ok(listRows(res.data) as unknown as T[]) : res;
  }

  public async read<T>(token: string, path: string): Promise<Result<T, ApiError>> {
    const res = await this.call(token, path);
    return res.success ? ok(res.data?.data as T) : res;
  }

  public async post<T>(token: string, path: string, body: object | undefined, headers: Record<string, string>): Promise<Result<T, ApiError>> {
    const res = await this.call(token, path, { method: "POST", headers, body: body && JSON.stringify(body) });
    return res.success ? ok(res.data?.data as T) : res;
  }
}
