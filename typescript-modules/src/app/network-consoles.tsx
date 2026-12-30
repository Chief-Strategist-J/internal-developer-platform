"use client";

/**
 * Network pages: one navigation entry per area, each built from its feature's own view.
 */
import React from "react";
import { Stack } from "@mantine/core";
import { AppRolloutsPage } from "../features/deployment-strategies/index";
import { MeshController, MeshHttpAdapter, MeshState, MeshViewComponent } from "../features/mesh/index";
import { RoutingController, RoutingHttpAdapter, RoutingState, RoutingViewComponent } from "../features/routing/index";
import { DomainsPanel } from "../features/service-catalog/index";
import { UI_SPACE } from "../shared/theme/theme";
import { AppSegmentedControl } from "../shared/ui/inputs";

export const NETWORK_NAV = [
  { id: "rollouts", name: "Rollouts", category: "Delivery", planned: false },
  { id: "mesh", name: "Service mesh", category: "Infrastructure", planned: false },
  { id: "routing", name: "Routing", category: "Infrastructure", planned: false },
  { id: "domains", name: "Domains", category: "Infrastructure", planned: false },
  { id: "mesh-observability", name: "Mesh observability", category: "Observability", planned: false }
];

/** Network configuration is split like the cluster runtimes: Kubernetes networking and private servers. Each choice is a URL hash. */
const PRIVATE_SERVERS = "server-deployment";
const KUBERNETES_PAGES = ["mesh", "mesh-observability", "routing", "domains"];
const open = (id: string) => { window.location.hash = id; };

function NetworkPage({ id, children }: Readonly<{ id: string; children: React.ReactNode }>) {
  const kubernetes = id !== PRIVATE_SERVERS;
  return (
    <Stack gap={UI_SPACE.lg}>
      <AppSegmentedControl aria-label="Network configuration" w="fit-content" value={kubernetes ? "kubernetes" : "private"} onChange={(value) => open(value === "private" ? PRIVATE_SERVERS : KUBERNETES_PAGES[0]!)} data={[{ value: "kubernetes", label: "Kubernetes networking" }, { value: "private", label: "Private servers" }]} />
      {kubernetes && <AppSegmentedControl aria-label="Kubernetes networking" w="fit-content" value={id} onChange={open} data={KUBERNETES_PAGES.map((page) => ({ value: page, label: NETWORK_NAV.find((n) => n.id === page)!.name }))} />}
      {children}
    </Stack>
  );
}

export function createNetworkApps(baseUrl: string) {
  const meshState = new MeshState();
  const routingState = new RoutingState();
  return {
    meshState,
    routingState,
    mesh: new MeshController(meshState, new MeshHttpAdapter(baseUrl)),
    routing: new RoutingController(routingState, new RoutingHttpAdapter(baseUrl))
  };
}

type Props = Readonly<{
  token: string;
  baseUrl: string;
  apps: ReturnType<typeof createNetworkApps>;
  domains: Omit<React.ComponentProps<typeof DomainsPanel>, "token">;
  deployRuns: React.ComponentProps<typeof AppRolloutsPage>["deployRuns"];
  privateServers: React.ReactNode;
}>;

export function buildNetworkConsoles({ token, baseUrl, apps, domains, deployRuns, privateServers }: Props): Record<string, React.ReactNode> {
  const mesh = { state: apps.meshState, controller: apps.mesh, token };
  const page = (id: string, children: React.ReactNode) => <NetworkPage key={id} id={id}>{children}</NetworkPage>;
  return {
    "rollouts": <AppRolloutsPage token={token} baseUrl={baseUrl} deployRuns={deployRuns} />,
    "mesh": page("mesh", <MeshViewComponent key="mesh" {...mesh} />),
    "routing": page("routing", <RoutingViewComponent state={apps.routingState} controller={apps.routing} token={token} />),
    "domains": page("domains", <DomainsPanel {...domains} token={token} />),
    "mesh-observability": page("mesh-observability", <MeshViewComponent key="mesh-observability" {...mesh} only="Observability" />),
    [PRIVATE_SERVERS]: page(PRIVATE_SERVERS, privateServers)
  };
}
