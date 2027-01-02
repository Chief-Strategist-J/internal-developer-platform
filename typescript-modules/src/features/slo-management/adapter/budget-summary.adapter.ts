/**
 * Blueprint: reads the budget summary of one SLO for the overview card.
 */
import { parseProblemPayload } from "../../../shared/errors/problem";
import { authHeaders } from "../../../shared/utils.live";
import { problem } from "../../../shared/utils.plain";

export type BudgetBanner = "FROZEN" | "OK" | "SLOW_BURN" | "SEVERE_BURN" | "CRITICAL_BURN" | "SUPPRESSED_LOW_TRAFFIC" | "None";

export interface BudgetSummary {
  readonly asOf: string;
  readonly sloId: string;
  readonly serviceName: string;
  readonly name: string;
  readonly targetPpm: number;
  readonly windowDays: number;
  readonly totalBudgetMs: number;
  readonly remainingMs: number | null;
  readonly usedBeforeTodayMs: number | null;
  readonly usedTodayMs: number | null;
  readonly availabilityPpm: number | null;
  readonly previousMonth: string;
  readonly availabilityDeltaPpm: number | null;
  readonly burnRate1hMilli: number | null;
  readonly burnRate6hMilli: number | null;
  readonly banner: BudgetBanner | null;
  readonly minTrafficFloor: number;
  readonly incident?: { readonly incidentId?: string };
}

export async function getBudgetSummary(base: string, token: string, sloId: string): Promise<BudgetSummary> {
  const response = await fetch(`${base}/api/v1/slo-management/slos/${encodeURIComponent(sloId)}/budget-summary`, { headers: authHeaders(token), cache: "no-store" });
  const body = await response.json().catch(() => null);
  if (!response.ok) {
    const parsed = parseProblemPayload(response.status, body, problem(response.status));
    throw Object.assign(new Error(parsed.detail), { problem: parsed });
  }
  return (body?.data ?? body) as BudgetSummary;
}
