/** A recent deploy run offered in the rollout run picker. Built by the app shell, never by another feature. */
export interface DeployRunOption {
  readonly id: string;
  readonly label: string;
  readonly workloadId: string;
  readonly targetImage: string;
}

export function findRunOption(options: readonly DeployRunOption[], id: string): DeployRunOption | undefined {
  return options.find((o) => o.id === id);
}

export function rolloutTargetFromRun(option: DeployRunOption | undefined, manualWorkload: string, manualImage: string): { workloadId: string; targetImage: string } {
  return option
    ? { workloadId: option.workloadId, targetImage: option.targetImage }
    : { workloadId: manualWorkload.trim(), targetImage: manualImage.trim() };
}
