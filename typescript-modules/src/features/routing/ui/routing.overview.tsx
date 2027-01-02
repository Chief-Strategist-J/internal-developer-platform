/**
 * Blueprint: routing overview: gateways, virtual services, destination rules and network changes.
 */
"use client";

import { IconDoorEnter, IconGitPullRequest, IconRoute, IconShieldCheck } from "@tabler/icons-react";
import { ROUTING_ENDPOINTS as E } from "../../../shared/constants/routing.constants";
import { SummaryCard, OverviewGrid, platformCluster, unwrap, type OverviewPageProps } from "../../../shared/ui/watch-card";
import { RoutingHttpAdapter } from "../adapter/routing.adapter";
import { routingUrl, type RoutingRow } from "../models/routing.model";

const get = async <T,>(path: string, token: string, baseUrl: string) =>
  await unwrap(new RoutingHttpAdapter(baseUrl).call({ method: "GET", path }, token)) as T;

const resource = (template: string, unit: string) => async (token: string, baseUrl: string) => {
  const list = await get<RoutingRow[]>(routingUrl(template, { clusterId: await platformCluster(token, baseUrl) }), token, baseUrl);
  return { headline: String(list.length), unit, items: list.map((r) => ({ name: r.name ?? r.id, detail: r.namespace, ...(r.state ? { state: r.state } : {}) })) };
};
const gateways = resource(E.gateways, "gateways");
const virtualServices = resource(E.virtualServices, "virtual services");
const destinationRules = resource(E.destinationRules, "destination rules");

interface Change { id: string; state: string; resourceKind: string; operation: string; environment: string }

const changes = async (token: string, baseUrl: string) => {
  const list = await get<Change[]>(routingUrl(E.networkChanges, {}, { cluster: await platformCluster(token, baseUrl) }), token, baseUrl);
  return { headline: String(list.length), unit: "network changes", states: list.map((c) => c.state), items: list.map((c) => ({ name: `${c.operation} ${c.resourceKind}`, detail: c.environment, state: c.state })) };
};

export function RoutingOverview({ token, baseUrl, open }: Readonly<OverviewPageProps>) {
  const card = { token, baseUrl, onAction: () => open("routing") };
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Gateways" icon={<IconDoorEnter size={16} aria-hidden="true" />} load={gateways} action="Open gateways" />
      <SummaryCard {...card} title="Virtual services" icon={<IconRoute size={16} aria-hidden="true" />} load={virtualServices} action="Open routes" />
      <SummaryCard {...card} title="Destination rules" icon={<IconShieldCheck size={16} aria-hidden="true" />} load={destinationRules} action="Open rules" />
      <SummaryCard {...card} title="Network changes" icon={<IconGitPullRequest size={16} aria-hidden="true" />} load={changes} action="Review changes" />
    </OverviewGrid>
  );
}
