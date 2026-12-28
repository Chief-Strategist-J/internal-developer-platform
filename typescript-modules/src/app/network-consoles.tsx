"use client";

/**
 * Network pages: one navigation entry per area, each built from its feature's own view.
 */
import React from "react";
import { AppRolloutsPage } from "../features/deployment-strategies/index";
import { MeshController, MeshHttpAdapter, MeshState, MeshViewComponent } from "../features/mesh/index";
import { RoutingController, RoutingHttpAdapter, RoutingState, RoutingViewComponent } from "../features/routing/index";
import { DomainsPanel } from "../features/service-catalog/index";

export const NETWORK_NAV = [
  { id: "rollouts", name: "Rollouts", category: "Delivery", planned: false },
  { id: "mesh", name: "Service mesh", category: "Infrastructure", planned: false },
  { id: "routing", name: "Routing", category: "Infrastructure", planned: false },
  { id: "domains", name: "Domains", category: "Infrastructure", planned: false },
  { id: "mesh-observability", name: "Mesh observability", category: "Observability", planned: false }
];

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
}>;

export function buildNetworkConsoles({ token, baseUrl, apps, domains, deployRuns }: Props): Record<string, React.ReactNode> {
  const mesh = { state: apps.meshState, controller: apps.mesh, token };
  return {
    "rollouts": <AppRolloutsPage token={token} baseUrl={baseUrl} deployRuns={deployRuns} />,
    "mesh": <MeshViewComponent key="mesh" {...mesh} />,
    "routing": <RoutingViewComponent state={apps.routingState} controller={apps.routing} token={token} />,
    "domains": <DomainsPanel {...domains} token={token} />,
    "mesh-observability": <MeshViewComponent key="mesh-observability" {...mesh} only="Observability" />
  };
}
