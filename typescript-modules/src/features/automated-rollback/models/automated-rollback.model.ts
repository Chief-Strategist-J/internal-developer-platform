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
