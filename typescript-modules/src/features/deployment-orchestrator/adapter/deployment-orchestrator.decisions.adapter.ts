import { httpError } from "../../../shared/errors/problem";
import { ok, err, Result } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";
import type { DecisionMember, DecisionRecordWire, NewDecisionInput, VoteChoice } from "../models/deployment-orchestrator.decision.model";

const RECORDS = "/api/v1/decision-records";

export class DecisionRecordApi {
  constructor(private readonly baseUrl: string) {}

  public list(token: string): Promise<Result<DecisionRecordWire[], Error>> {
    return this.rows<DecisionRecordWire>(RECORDS, token);
  }

  public members(token: string): Promise<Result<DecisionMember[], Error>> {
    return this.rows<DecisionMember>("/api/v1/decision-record-members", token);
  }

  public create(input: NewDecisionInput, token: string): Promise<Result<DecisionRecordWire, Error>> {
    return this.post(RECORDS, input, token);
  }

  public vote(record: DecisionRecordWire, choice: VoteChoice, comment: string, token: string): Promise<Result<DecisionRecordWire, Error>> {
    return this.post(`${RECORDS}/${encodeURIComponent(record.id)}/votes`, { choice, comment }, token, record.version);
  }

  public adopt(record: DecisionRecordWire, rationale: string, followUpOwnerId: string, token: string): Promise<Result<DecisionRecordWire, Error>> {
    return this.post(`${RECORDS}/${encodeURIComponent(record.id)}/adopt`, { rationale, followUpOwnerId }, token, record.version);
  }

  private async rows<T>(path: string, token: string): Promise<Result<T[], Error>> {
    try {
      const { response, body } = await fetchAllPages(`${this.baseUrl}${path}`, { method: "GET", headers: { "Authorization": `Bearer ${token}` } });
      if (!response.ok) return err(httpError(response.status, body, body?.detail ?? body?.title ?? `Request failed: HTTP ${response.status}`));
      return ok((body?.data?.items ?? []) as T[]);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  private async post(path: string, body: object, token: string, version?: number): Promise<Result<DecisionRecordWire, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}${path}`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "Authorization": `Bearer ${token}`, "Idempotency-Key": newIdempotencyKey(), ...(version === undefined ? {} : { "If-Match": `"${version}"` }) },
        body: JSON.stringify(body)
      });
      const envelope = await response.json().catch(() => ({})) as { data?: DecisionRecordWire; detail?: string; title?: string };
      if (!response.ok || !envelope.data) return err(httpError(response.status, envelope, envelope.detail ?? envelope.title ?? `Request failed: HTTP ${response.status}`));
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
