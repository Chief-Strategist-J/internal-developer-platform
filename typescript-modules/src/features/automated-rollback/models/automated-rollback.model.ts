export interface RollbackEventModel {
  readonly publicId: string;
  readonly serviceName: string;
  readonly rolloutId: string;
  readonly abortedSha: string;
  readonly targetSha: string;
  readonly mode: string;
  readonly status: string;
  readonly reason: string;
  readonly revertPrUrl?: string;
  readonly deployRunId?: string;
  readonly imageDigest?: string;
  readonly createdAt: string;
  readonly version: number;
}

export type { LiveSettings as EffectiveSettingsModel } from "../../../shared/types/flow.types";

export interface TriggerRollbackModel {
  readonly serviceName: string;
  readonly rolloutId: string;
  readonly abortedSha: string;
  readonly targetSha: string;
  readonly mode: "CANARY_ABORT" | "POST_PROMOTION";
  readonly reason: string;
  readonly newWritesReadableByOldVersion: boolean;
}

/** A deploy run offered in the rollback run picker. Built by the app shell, never by another feature. */
export interface RollbackRunOption {
  readonly id: string;
  readonly label: string;
}

export interface RollbackTargetRun {
  readonly runId: string;
  readonly serviceName: string;
  readonly environment: string;
  readonly imageRepository: string;
  readonly imageDigest: string;
  readonly commitSha: string;
  readonly ref: string;
}

export interface RollbackTargetModel {
  readonly deployRunId: string;
  readonly serviceName: string;
  readonly environment: string;
  readonly current: RollbackTargetRun | null;
  readonly target: RollbackTargetRun | null;
  readonly canRollBack: boolean;
  readonly reason: string;
}

/** Body for the trigger endpoint: with a run chosen only the run id is sent, the backend derives the rest. */
export function buildTriggerBody(form: TriggerRollbackModel, deployRunId: string): Record<string, unknown> {
  const common = { mode: form.mode, reason: form.reason, newWritesReadableByOldVersion: form.newWritesReadableByOldVersion };
  return deployRunId ? { deployRunId, ...common } : { serviceName: form.serviceName, rolloutId: form.rolloutId, abortedSha: form.abortedSha, targetSha: form.targetSha, ...common };
}

export function canTriggerRollback(form: TriggerRollbackModel, deployRunId: string, target: RollbackTargetModel | null): boolean {
  if (!form.reason) return false;
  if (deployRunId) return Boolean(target?.canRollBack);
  return Boolean(form.serviceName && form.rolloutId && form.abortedSha && form.targetSha);
}
