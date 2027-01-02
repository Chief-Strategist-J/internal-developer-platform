import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { ROLLBACK_RULE_MESSAGES } from "../models/automated-rollback.descriptions";
import { EffectiveSettingsModel, RollbackEventModel, RollbackTargetModel } from "../models/automated-rollback.model";
import { fetchAllPages } from "../../../shared/utils.pages";

const BASE = "/api/v1/automated-rollback";

export class AutomatedRollbackHttpAdapter {
  private readonly baseUrl: string;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl;
  }

  public async listRollbacks(token: string): Promise<Result<readonly RollbackEventModel[], Error>> {
    const res = await this.call<RollbackEventModel[] | { items?: RollbackEventModel[] }>("GET", "/rollbacks", token);
    if (!res.success) return res;
    return ok(Array.isArray(res.data) ? res.data : res.data.items ?? []);
  }

  public getSettings(token: string): Promise<Result<EffectiveSettingsModel, Error>> {
    return this.call("GET", "/settings", token);
  }

  public saveSettings(token: string, version: number, settings: Record<string, unknown>): Promise<Result<EffectiveSettingsModel, Error>> {
    return this.call("PATCH", "/settings", token, { settings }, { "If-Match": `"${version}"` });
  }

  public trigger(token: string, body: Record<string, unknown>): Promise<Result<RollbackEventModel, Error>> {
    return this.call("POST", "/rollbacks", token, body);
  }

  public getTarget(token: string, deployRunId: string): Promise<Result<RollbackTargetModel, Error>> {
    return this.call("GET", `/rollbacks/targets?deployRunId=${encodeURIComponent(deployRunId)}`, token);
  }

  public reconcileGit(token: string, r: RollbackEventModel, mergedSha: string, rolloutHealthy: boolean): Promise<Result<unknown, Error>> {
    return this.call("POST", `/rollbacks/${encodeURIComponent(r.publicId)}:reconcile-git`, token,
      { revertPrUrl: r.revertPrUrl ?? "", mergedSha, argocdSyncedSha: mergedSha, rolloutHealthy }, { "If-Match": `"${r.version}"` });
  }

  // No endpoint returns a freeze's version, so the first call learns it from the 412 ETag.
  public async resetBreaker(token: string, serviceName: string, approvedBy: string, rootCause: string): Promise<Result<unknown, Error>> {
    const path = `/freezes/${encodeURIComponent(serviceName)}/breaker:reset`;
    let etag = "";
    const first = await this.call("POST", path, token, { approvedBy, rootCause }, { "If-Match": '"0"' }, (r) => { etag = r.status === 412 ? r.headers.get("ETag") ?? "" : ""; });
    return etag ? this.call("POST", path, token, { approvedBy, rootCause }, { "If-Match": etag }) : first;
  }

  public markFalsePositive(token: string, publicId: string, reason: string): Promise<Result<unknown, Error>> {
    return this.call("POST", `/rollbacks/${encodeURIComponent(publicId)}:mark-false-positive`, token, { reason });
  }

  private async call<T>(method: string, path: string, token: string, body?: unknown, extra: Record<string, string> = {}, inspect?: (r: Response) => void): Promise<Result<T, Error>> {
    try {
      const { response, body: page } = await fetchAllPages(`${this.baseUrl}${BASE}${path}`, {
        method,
        headers: {
          Authorization: `Bearer ${token}`,
          ...(body ? { "Content-Type": "application/json", "Idempotency-Key": newIdempotencyKey() } : {}),
          ...extra
        },
        ...(body ? { body: JSON.stringify(body) } : {})
      });
      inspect?.(response);
      const payload = page as { data?: T; detail?: string; errors?: Array<{ pointer: string; detail: string; rule?: string }> } | null;
      if (!response.ok || !payload || payload.data === undefined) {
        const fields = payload?.errors?.map((e) => `${e.pointer.split("/").pop()}: ${e.detail}`).join("; ");
        const stale = response.status === 412 ? "Someone else changed this. Reload and try again." : undefined;
        const rule = ROLLBACK_RULE_MESSAGES[payload?.errors?.find((e) => e.rule && ROLLBACK_RULE_MESSAGES[e.rule])?.rule ?? ""];
        return err(httpError(response.status, payload, stale ?? rule ?? fields ?? payload?.detail ?? `Request failed: HTTP ${response.status}`));
      }
      return ok(payload.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
