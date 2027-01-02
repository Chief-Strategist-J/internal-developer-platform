import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";

const ROUNDS_PATH = "/api/v1/voting-rounds";

export interface VotingItemModel { id: string; title: string; description: string; myVotes: number; totalVotes?: number }
export interface VotingRoundModel { id: string; title: string; votesPerPerson: number; maxVotesPerItem: number; closesAt: string; closed: boolean; createdAt: string; items: readonly VotingItemModel[] }
export interface VotingRoundInput { title: string; votesPerPerson: number; maxVotesPerItem: number; closesAt: string; items: readonly { title: string; description: string }[] }

export class VotingHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async list(token: string): Promise<Result<readonly VotingRoundModel[], Error>> {
    const res = await this.call<{ items: VotingRoundModel[] }>(token, "GET", ROUNDS_PATH);
    return res.success ? ok(res.data.items) : res;
  }

  public create(token: string, input: VotingRoundInput): Promise<Result<VotingRoundModel, Error>> {
    return this.call<VotingRoundModel>(token, "POST", ROUNDS_PATH, input);
  }

  public changeVote(token: string, roundId: string, itemId: string, method: "POST" | "DELETE"): Promise<Result<VotingRoundModel, Error>> {
    return this.call<VotingRoundModel>(token, method, `${ROUNDS_PATH}/${encodeURIComponent(roundId)}/items/${encodeURIComponent(itemId)}/votes`);
  }

  private async call<T>(token: string, method: string, path: string, body?: unknown): Promise<Result<T, Error>> {
    try {
      const { response, body: payload } = await fetchAllPages(`${this.baseUrl}${path}`, {
        method,
        cache: "no-store",
        headers: {
          Authorization: `Bearer ${token}`,
          ...(method !== "GET" ? { "Idempotency-Key": newIdempotencyKey() } : {}),
          ...(body !== undefined ? { "Content-Type": "application/json" } : {})
        },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      if (response.ok && payload?.data !== undefined) return ok(payload.data as T);
      return err(httpError(response.status, payload, payload?.detail ?? `Request failed: HTTP ${response.status}`));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
