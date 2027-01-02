"use client";

/**
 * Network pages: one navigation entry per area, each built from its feature's own view.
 */
import React from "react";
import { Stack } from "@mantine/core";
import { MeshController, MeshHttpAdapter, MeshState, MeshViewComponent } from "../features/mesh/index";
import { RoutingController, RoutingHttpAdapter, RoutingState, RoutingViewComponent } from "../features/routing/index";
import { DomainsPanel } from "../features/service-catalog/index";
import { UI_SPACE } from "../shared/theme/theme";
import { AppSegmentedControl } from "../shared/ui/inputs";
import { OverviewTabs } from "./overview-tabs";

export const NETWORK_NAV = [
  { id: "mesh", name: "Service mesh", category: "Infrastructure", planned: false },
  { id: "routing", name: "Routing", category: "Infrastructure", planned: false },
  { id: "domains", name: "Domains", category: "Infrastructure", planned: false }
];

/** Network configuration for Kubernetes networking. Each choice is a URL hash. */
const KUBERNETES_PAGES = ["mesh", "routing", "domains"];
const open = (id: string) => { window.location.hash = id; };

function NetworkPage({ id, token, children }: Readonly<{ id: string; token: string; children: React.ReactNode }>) {
  return (
    <Stack gap={UI_SPACE.lg}>
      <AppSegmentedControl aria-label="Kubernetes networking" w="fit-content" value={id} onChange={open} data={KUBERNETES_PAGES.map((page) => ({ value: page, label: NETWORK_NAV.find((n) => n.id === page)!.name }))} />
      <OverviewTabs id={id} label="Console" token={token} open={open}>{children}</OverviewTabs>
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
}>;

export function buildNetworkConsoles({ token, apps, domains }: Props): Record<string, React.ReactNode> {
  const mesh = { state: apps.meshState, controller: apps.mesh, token };
  const page = (id: string, children: React.ReactNode) => <NetworkPage key={id} id={id} token={token}>{children}</NetworkPage>;
  return {
    "mesh": page("mesh", <MeshViewComponent key="mesh" {...mesh} />),
    "routing": page("routing", <RoutingViewComponent state={apps.routingState} controller={apps.routing} token={token} />),
    "domains": page("domains", <DomainsPanel {...domains} token={token} />)
  };
}
