"use client";

/**
 * Routing view: renders state and dispatches actions.
 */
import { useState } from "react";
import { Badge, Box, Code, Group, Paper, Stack, Tabs } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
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
    <Stack gap={16}>
      <SectionHeader
        title="Routing"
        subtitle="Gateways, routes, traffic policy and their GitOps changes"
        badge={clusterId ? <Badge size="xs" radius="sm" variant="dot" color="green">Cluster: <Code fz={10}>{clusterId}</Code></Badge> : undefined}
      />
      <Paper withBorder radius="md" px={12} py={10} bg="var(--bg-surface)">
        <Group align="flex-end" wrap="wrap" gap={8}>
          <Box style={{ flex: "1 1 240px", maxWidth: 420, minWidth: 0 }}>
            <RefInput label="Cluster ID" value={draft} onChange={(e) => setDraft(e.currentTarget.value.trim())} />
          </Box>
          <AppButton disabled={!draft} onClick={load}>Load cluster</AppButton>
        </Group>
      </Paper>
      <Tabs value={tab} onChange={(value) => value && setTab(value)}>
        <Tabs.List className="portal-tabs-list">{TABS.map((name) => <Tabs.Tab key={name} value={name}>{name}</Tabs.Tab>)}</Tabs.List>
      </Tabs>
      {tab === "Traffic policy" && <RoutingPolicy {...body} />}
      {tab === "Network changes" && <RoutingChanges {...body} />}
      {tab === "Delivery settings" && <RoutingPlatform controller={controller} token={token} />}
      {!clusterId && (kind || tab === "Delivery settings") && (
        <NoticeAlert notice={{ ok: true, severity: "info", text: "Enter a cluster ID." }} />
      )}
      {clusterId && kind && <RoutingResources key={`${tab}:${clusterId}`} kind={kind} {...body} />}
      {clusterId && tab === "Delivery settings" && <RoutingDelivery {...body} />}
    </Stack>
  );
}
