"use client";

/**
 * Routing view: renders state and dispatches actions.
 */
import { useState } from "react";
import { Alert, Button, Group, Tabs } from "@mantine/core";
import { SectionHeader } from "../../../shared/ui/section-header";
import type { RoutingController } from "../controller/routing.controller";
import { KINDS } from "../models/routing.model";
import type { RoutingState } from "../state/routing.state";
import { RoutingChanges } from "./routing.changes.view";
import { RoutingResources } from "./routing.resource.view";
import { RoutingDelivery, RoutingPlatform, RoutingPolicy } from "./routing.settings.view";
import { RefInput } from "../../../shared/ui/ref-input";

type Props = Readonly<{ state: RoutingState; controller: RoutingController; token: string }>;

const TABS = [...KINDS.map((k) => k.label), "Traffic policy", "Network changes", "Delivery settings"];

export function RoutingViewComponent({ state, controller, token }: Props) {
  const [clusterId, setClusterId] = useState(state.clusterId);
  const [draft, setDraft] = useState(state.clusterId);
  const [tab, setTab] = useState(TABS[0]!);
  const load = () => { controller.chooseCluster(draft); setClusterId(draft); };
  const body = { controller, clusterId, token };
  const kind = KINDS.find((k) => k.label === tab);
  return (
    <>
      <SectionHeader title="Routing" subtitle="Gateways, routes, traffic policy and their GitOps changes" />
      <Group align="flex-end" my="sm">
        <RefInput label="Cluster ID" value={draft} onChange={(e) => setDraft(e.currentTarget.value.trim())} />
        <Button disabled={!draft} onClick={load}>Load cluster</Button>
      </Group>
      <Tabs value={tab} onChange={(value) => value && setTab(value)} mb="sm">
        <Tabs.List>{TABS.map((name) => <Tabs.Tab key={name} value={name}>{name}</Tabs.Tab>)}</Tabs.List>
      </Tabs>
      {tab === "Traffic policy" && <RoutingPolicy {...body} />}
      {tab === "Network changes" && <RoutingChanges {...body} />}
      {tab === "Delivery settings" && <RoutingPlatform controller={controller} token={token} />}
      {!clusterId && (kind || tab === "Delivery settings") && <Alert>Enter a cluster ID.</Alert>}
      {clusterId && kind && <RoutingResources key={`${tab}:${clusterId}`} kind={kind} {...body} />}
      {clusterId && tab === "Delivery settings" && <RoutingDelivery {...body} />}
    </>
  );
}
