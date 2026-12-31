import type { AppDeploymentRow } from "./deployment-orchestrator.app-deployment.model";
import type { DeploymentRunModel } from "./deployment-orchestrator.model";

export interface Deployed {
  readonly name: string;
  readonly environment: string;
  readonly image: string;
  readonly digest: string;
  readonly source: "code" | "image";
  readonly deployedAt: string;
}

/** The newest successful deployment of each application in each environment, newest first. */
export function deployedNow(runs: readonly DeploymentRunModel[], apps: readonly AppDeploymentRow[]): Deployed[] {
  const all: Deployed[] = [
    ...runs.filter((r) => r.status === "READY").map((r) => ({ name: r.service_name, environment: r.environment, image: r.image_repository, digest: r.image_digest, source: "code" as const, deployedAt: r.updated_at })),
    ...apps.filter((a) => a.status === "SUCCEEDED").map((a) => ({ name: a.appName, environment: a.environment, image: a.image.repository, digest: "", source: "image" as const, deployedAt: a.createdAt }))
  ].sort((a, b) => Date.parse(b.deployedAt) - Date.parse(a.deployedAt));
  const seen = new Set<string>();
  return all.filter((d) => {
    const key = `${d.name}\n${d.environment}`;
    return !seen.has(key) && Boolean(seen.add(key));
  });
}

export interface LiveWorkload {
  readonly namespace: string;
  readonly name: string;
  readonly image: string;
  readonly desired: number;
  readonly ready: number;
  readonly managed: boolean;
}

export interface NodeImage {
  readonly repository: string;
  readonly digest: string;
}

/** What the cluster is running now, with the digest and the date of the record that put it there. */
export function liveDeployments(workloads: readonly LiveWorkload[], records: readonly Deployed[]) {
  return workloads.filter((w) => w.managed).map((w) => {
    const [image = w.image, digest = ""] = w.image.split("@");
    const record = records.find((d) => d.name === w.name && d.image === image);
    return { ...w, image, digest, deployedAt: record?.deployedAt ?? "" };
  });
}

export interface BuiltImage {
  readonly runId: string;
  readonly name: string;
  readonly image: string;
  readonly digest: string;
  readonly builtAt: string;
  readonly deployed: boolean;
}

/** Every image a run has produced, once each, newest first; a failed rollout still leaves its image built. */
export function builtImages(runs: readonly DeploymentRunModel[], deployed: readonly { readonly digest: string }[]): BuiltImage[] {
  const running = new Set(deployed.map((d) => d.digest).filter(Boolean));
  const seen = new Set<string>();
  return runs
    .filter((r) => r.image_digest)
    .map((r) => ({ runId: r.id, name: r.service_name, image: r.image_repository, digest: r.image_digest, builtAt: r.build_finished_at ?? r.created_at, deployed: running.has(r.image_digest) }))
    .sort((a, b) => Date.parse(b.builtAt) - Date.parse(a.builtAt))
    .filter((b) => !seen.has(b.digest) && Boolean(seen.add(b.digest)));
}
