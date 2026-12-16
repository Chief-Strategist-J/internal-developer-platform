import type { DeploymentRunModel } from "../features/deployment-orchestrator/models/deployment-orchestrator.model";

export interface RunOption {
  readonly id: string;
  readonly label: string;
  readonly workloadId: string;
  readonly targetImage: string;
}

/** READY runs as picker options. workloadId is the service name and targetImage is repo@digest, as the strategies API derives them. */
export function readyRunOptions(runs: readonly DeploymentRunModel[]): RunOption[] {
  return runs
    .filter((r) => r.status === "READY")
    .map((r) => ({
      id: r.id,
      label: `${r.service_name} · ${r.environment} · ${r.image_digest.slice(7, 19)} · ${new Date(r.created_at).toLocaleString()}`,
      workloadId: r.service_name,
      targetImage: `${r.image_repository}@${r.image_digest}`
    }));
}
