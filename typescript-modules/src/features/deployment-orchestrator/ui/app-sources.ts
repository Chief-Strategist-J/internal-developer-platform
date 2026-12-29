"use client";

import { useEffect, useState } from "react";
import { listRows } from "../../../shared/backend-lists";
import { authHeaders } from "../../../shared/utils.live";
import { fetchAllPages } from "../../../shared/utils.pages";

export interface Choice { options: { value: string; label: string }[]; strict?: boolean; empty?: string }
export type Choices = Readonly<Record<string, Choice>>;
export interface Repository { repositoryId: string; owner: string; name: string; defaultBranch: string }

type Row = Record<string, unknown>;
const text = (row: Row, ...keys: string[]) => keys.map((k) => row[k]).find((v): v is string => typeof v === "string" && v !== "") ?? "";
const options = (rows: Row[], value: (r: Row) => string, label: (r: Row) => string = value) =>
  [...new Map(rows.map((r) => [value(r), label(r) || value(r)])).entries()].filter(([v]) => v).map(([v, l]) => ({ value: v, label: l }));

/** One list, read only while `path` is set. A list that fails to load leaves its field empty. */
function useRows(token: string, path: string): Row[] {
  const [rows, setRows] = useState<Row[]>([]);
  useEffect(() => {
    let live = true;
    setRows([]);
    if (token && path) {
      void fetchAllPages(path, { headers: authHeaders(token), cache: "no-store" })
        .then(({ response, body }) => { if (live && response.ok) setRows(listRows(body) as Row[]); })
        .catch(() => undefined);
    }
    return () => { live = false; };
  }, [token, path]);
  return rows;
}

interface SourceNeeds {
  repositoryId: string;
  apps: readonly { ownerTeam?: string }[];
  environmentNames: readonly { value: string; label: string }[];
  clusters: boolean;
  hosts: boolean;
  network: boolean;
  gatewayClusterId: string;
}

/** What the registration forms can offer from the platform's own lists. Each list is read only when its field is on screen. */
export function useAppSources(token: string, needs: SourceNeeds) {
  const { repositoryId, gatewayClusterId } = needs;
  const repositories = useRows(token, "/api/v1/source-control/repositories");
  const registries = useRows(token, "/api/v1/registries");
  const branches = useRows(token, repositoryId ? `/api/v1/source-control/repositories/${encodeURIComponent(repositoryId)}/branches` : "");
  const clusters = useRows(token, needs.clusters ? "/api/v1/clusters" : "");
  const hosts = useRows(token, needs.hosts ? "/api/v1/docker/hosts" : "");
  const domains = useRows(token, needs.network ? "/api/v1/domains" : "");
  const gateways = useRows(token, needs.network && gatewayClusterId ? `/api/v1/clusters/${encodeURIComponent(gatewayClusterId)}/mesh/gateways` : "");

  const application: Choices = {
    repositoryId: { strict: true, empty: "Connect a repository under Source control first", options: options(repositories, (r) => text(r, "repositoryId"), (r) => `${text(r, "owner")}/${text(r, "name")}`) },
    registryId: { strict: true, empty: "No registry is added yet", options: options(registries, (r) => text(r, "registryId", "id"), (r) => text(r, "name")) },
    branch: { options: options(branches, (r) => text(r, "name")) },
    ownerTeam: { options: options(needs.apps as unknown as Row[], (r) => text(r, "ownerTeam")) }
  };
  const environment: Choices = {
    name: { options: [...needs.environmentNames] },
    clusterId: { strict: true, empty: "Connect a cluster under Cluster overview first", options: options(clusters, (r) => text(r, "id", "clusterId"), (r) => text(r, "name", "displayName")) },
    hostId: { strict: true, empty: "No Docker host is added yet", options: options(hosts, (r) => text(r, "id"), (r) => text(r, "name")) }
  };
  const network: Choices = {
    domainId: { strict: true, empty: "No domain is added yet. Add and verify one under Service catalog.", options: options(domains, (r) => text(r, "id"), (r) => [text(r, "hostname"), text(r, "status")].filter(Boolean).join(" - ")) },
    gatewayId: { strict: true, empty: "This cluster has no mesh gateway", options: options(gateways, (r) => text(r, "id"), (r) => text(r, "name")) }
  };
  return { repositories: repositories as unknown as Repository[], application, environment, network };
}
