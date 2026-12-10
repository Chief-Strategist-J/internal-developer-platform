import { RollbackEventModel } from "./automated-rollback.model";

export type ProgressState = "done" | "now" | "todo" | "failed";

// Order of the real pipeline; see docs/features/automated-rollback/diagrams.md section 6.
export const PROGRESS_STEPS = ["requested", "traffic", "scaled", "revert", "synced", "unfreeze"] as const;
export type ProgressStep = (typeof PROGRESS_STEPS)[number];

const CURRENT: Readonly<Record<string, ProgressStep>> = {
  DETECTED: "traffic", PAUSED_INCONCLUSIVE: "traffic", ABORTING: "traffic", ABORTED: "revert", REVERT_PR_OPENED: "synced", ROLLED_BACK: "unfreeze"
};

export function rollbackProgress(r: Pick<RollbackEventModel, "status" | "revertPrUrl">): Record<ProgressStep, ProgressState> {
  const failedAt: ProgressStep = r.revertPrUrl ? "synced" : "traffic";
  const current = r.status === "FAILED" ? failedAt : CURRENT[r.status] ?? "traffic";
  const at = PROGRESS_STEPS.indexOf(current);
  return Object.fromEntries(PROGRESS_STEPS.map((step, i) => [step, i < at ? "done" : i > at ? "todo" : r.status === "FAILED" ? "failed" : "now"])) as Record<ProgressStep, ProgressState>;
}
