import type { ClusterSnapshot } from "./cluster-inventory";

export type RefKind = "namespace" | "application" | "serviceId" | "imageRepository" | "imageDigest" | "cluster" | "environment" | "tenant" | "repository";
export interface RefSources { tenant: string; snapshot: ClusterSnapshot | null; services: { id: string; name: string }[]; repositories: string[] }

const BY_LABEL: readonly [RegExp, RefKind][] = [
  [/^namespace/i, "namespace"],
  [/^(workload name|service name|service)\b(?! id)/i, "application"],
  [/^service id/i, "serviceId"],
  [/^(image repository|target image)/i, "imageRepository"],
  [/digest/i, "imageDigest"],
  [/^(cluster id|primary cluster|dr cluster)/i, "cluster"],
  [/^(environment|target env|source env)/i, "environment"],
  [/^tenant/i, "tenant"]
];

export const kindFor = (label: string): RefKind | null => BY_LABEL.find(([pattern]) => pattern.test(label))?.[1] ?? null;

export function optionsFor(kind: RefKind | null, s: RefSources): string[] {
  const images = s.snapshot?.apps.map((a) => a.image) ?? [];
  const found: Record<RefKind, string[]> = {
    namespace: s.snapshot?.namespaces ?? [],
    application: [...(s.snapshot?.apps.map((a) => a.name) ?? []), ...s.services.map((v) => v.name)],
    serviceId: s.services.map((v) => v.id),
    imageRepository: images.map((i) => i.split("@")[0]!.replace(/:[^:/]+$/, "")),
    imageDigest: images.filter((i) => i.includes("@")).map((i) => i.split("@")[1]!),
    cluster: s.snapshot ? [s.snapshot.cluster] : [],
    environment: s.snapshot?.namespaces ?? [],
    tenant: s.tenant ? [s.tenant] : [],
    repository: s.repositories
  };
  return kind ? [...new Set(found[kind].filter(Boolean))].sort() : [];
}
