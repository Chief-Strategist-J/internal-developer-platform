import { ok, err, Result } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { authHeaders } from "../../../shared/utils.live";
import { RegisterServiceInputModel, ServiceDescriptorModel } from "../models/service-catalog.model";
import { fetchAllPages } from "../../../shared/utils.pages";
import { problem } from "../../../shared/utils.plain";
import { DomainRequest } from "../models/service-catalog.domains.model";

function newTraceparent(): string {
  const hex = (bytes: number) => Array.from(crypto.getRandomValues(new Uint8Array(bytes)), (b) => b.toString(16).padStart(2, "0")).join("");
  return `00-${hex(16)}-${hex(8)}-01`;
}

export interface ServiceCatalogApiPort {
  listServices(token: string, traceId?: string): Promise<Result<ServiceDescriptorModel[], Error>>;
  registerService(input: RegisterServiceInputModel, token: string, traceId?: string): Promise<Result<ServiceDescriptorModel, Error>>;
  read(path: string, token: string): Promise<Result<unknown, Error>>;
  send(request: DomainRequest, token: string): Promise<Result<unknown, Error>>;
}

export class ServiceCatalogHttpAdapter implements ServiceCatalogApiPort {
  private readonly baseUrl: string;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl;
  }

  public async listServices(token: string, traceId?: string): Promise<Result<ServiceDescriptorModel[], Error>> {
    try {
      const { response, body } = await fetchAllPages(`${this.baseUrl}/api/v1/services`, {
        method: "GET",
        headers: {
          ...authHeaders(token),
          ...(traceId ? { "X-Trace-Id": traceId } : {})
        }
      });
      if (!response.ok) {
        return err(new Error(`Failed to list services: HTTP ${response.status}`));
      }
      const envelope = body as { data: ServiceDescriptorModel[] };
      return ok(envelope.data ?? []);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async registerService(input: RegisterServiceInputModel, token: string, traceId?: string): Promise<Result<ServiceDescriptorModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/services`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          ...authHeaders(token),
          "Idempotency-Key": newIdempotencyKey(),
          ...(traceId ? { "X-Trace-Id": traceId } : {})
        },
        body: JSON.stringify(input)
      });
      if (!response.ok) {
        return err(new Error(`Failed to register service: HTTP ${response.status}`));
      }
      const envelope = await response.json() as { data: ServiceDescriptorModel };
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async read(path: string, token: string): Promise<Result<unknown, Error>> {
    return this.result(() => fetchAllPages(`${this.baseUrl}${path}`, { headers: { ...authHeaders(token), traceparent: newTraceparent() }, cache: "no-store" }));
  }

  public async send(request: DomainRequest, token: string): Promise<Result<unknown, Error>> {
    return this.result(async () => {
      const response = await fetch(`${this.baseUrl}${request.path}`, {
        method: request.method,
        headers: {
          ...authHeaders(token),
          traceparent: newTraceparent(),
          "Idempotency-Key": newIdempotencyKey(),
          ...(request.body === undefined ? {} : { "Content-Type": request.method === "PATCH" ? "application/merge-patch+json" : "application/json" }),
          ...(request.version === undefined ? {} : { "If-Match": `"${request.version}"` })
        },
        body: request.body === undefined ? undefined : JSON.stringify(request.body)
      });
      return { response, body: await response.json().catch(() => null) };
    });
  }

  private async result(call: () => Promise<{ response: Response; body: any }>): Promise<Result<unknown, Error>> {
    try {
      const { response, body } = await call();
      if (!response.ok) return err(new Error(body?.traceId ? `${problem(response.status)} Reference: ${body.traceId}` : problem(response.status)));
      return ok(body?.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
