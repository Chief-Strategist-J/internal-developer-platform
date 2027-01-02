"use client";

/**
 * Mesh view: renders state and dispatches actions.
 */
import { useState } from "react";
import { Alert, Group, Paper, Stack, Tabs, Text } from "@mantine/core";
import { IconAlertTriangle } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { ProblemAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import { problemFrom } from "../../../shared/errors/problem";
import type { MeshController } from "../controller/mesh.controller";
import { CLUSTER_PANELS, OBSERVABILITY_PANELS, type MeshPanel, type MeshSettings, type MeshTarget } from "../models/mesh.model";
import type { MeshState } from "../state/mesh.state";
import { MeshData, useMeshRead } from "./mesh.data.view";
import { MeshNamespaces } from "./mesh.namespaces.view";
import { MeshServices } from "./mesh.services.view";
import { MeshSettingsForm } from "./mesh.settings.view";
import { RefInput } from "../../../shared/ui/ref-input";

type Props = Readonly<{ state: MeshState; controller: MeshController; token: string; only?: "Observability" }>;
type BodyProps = Readonly<{ controller: MeshController; target: MeshTarget; token: string }>;

const TABS = ["Cluster", "Namespaces", "Services", "Observability", "Settings"];

function PanelGroup({ panels, controller, target, token }: BodyProps & { readonly panels: readonly MeshPanel[] }) {
  const [active, setActive] = useState(panels[0]!.label);
  const panel = panels.find((p) => p.label === active)!;
  return (
    <Stack gap={UI_SPACE.lg}>
      <Tabs value={active} onChange={(value) => value && setActive(value)}>
        <Tabs.List className="portal-tabs-list">{panels.map((p) => <Tabs.Tab key={p.label} value={p.label}>{p.label}</Tabs.Tab>)}</Tabs.List>
      </Tabs>
      <MeshData id={`${active}:${target.clusterId}:${target.minutes}`} load={() => controller.load(panel, target, token)} />
    </Stack>
  );
}

function TraceLookup({ controller, target, token }: BodyProps) {
  const [draft, setDraft] = useState("");
  const [traceId, setTraceId] = useState("");
  return (
    <Stack gap={UI_SPACE.lg}>
      <Group align="flex-end" wrap="wrap" gap={UI_SPACE.sm}>
        <AppTextInput label="Trace ID" value={draft} onChange={(e) => setDraft(e.currentTarget.value.trim())} />
        <AppButton disabled={!draft} onClick={() => setTraceId(draft)}>Open trace</AppButton>
      </Group>
      {traceId && <MeshData id={`trace:${traceId}`} load={() => controller.trace({ ...target, traceId }, token)} />}
    </Stack>
  );
}

export function MeshViewComponent({ state, controller, token, only }: Props) {
  const [target, setTarget] = useState(state.target);
  const [draft, setDraft] = useState(state.target.clusterId);
  const [tab, setTab] = useState<string>(only ?? TABS[0]!);
  const choose = (next: MeshTarget) => { controller.choose(next); setTarget(next); };
  const { result, reload } = useMeshRead(() => controller.settings(token), "settings");
  const settings = result?.success ? (result.data as MeshSettings) : null;
  const choices = (settings?.windowChoicesMinutes ?? []).map(String);
  const blocked = settings?.configured === false;
  // A failed settings read does not block: each panel then shows its own error.
  const ready = result !== null && !blocked;
  // The observability page has no tab bar, so saving must lead back to it.
  const saved = () => { reload(); if (only) setTab(only); };
  const body = { controller, target: { ...target, minutes: target.minutes || (choices[0] ?? "") }, token };
  return (
    <Stack gap={UI_SPACE.lg} w="100%">
      <SectionHeader title={only ? "Mesh observability" : "Mesh"} subtitle="Istio status, namespaces, services and telemetry of the cluster" />
      <Paper withBorder p={UI_SPACE.lg} radius="lg" bg="var(--bg-surface)">
        <form onSubmit={(e) => { e.preventDefault(); choose({ ...target, clusterId: draft }); }}>
        <Group align="flex-end" wrap="wrap" gap={UI_SPACE.sm}>
          <RefInput label="Cluster ID" required value={draft} onChange={(e) => setDraft(e.currentTarget.value.trim())} />
          <AppSelect label="Time window (minutes)" data={choices} value={body.target.minutes || null} onChange={(minutes) => minutes && choose({ ...target, minutes })} />
          <AppButton type="submit">Load cluster</AppButton>
        </Group>
        </form>
      </Paper>
      {!only && (
        <Paper withBorder p={0} px={UI_SPACE.lg} radius="lg" bg="var(--bg-surface)">
          <Tabs value={tab} onChange={(value) => value && setTab(value)}>
            <Tabs.List className="portal-tabs-list">{TABS.map((name) => <Tabs.Tab key={name} value={name}>{name}</Tabs.Tab>)}</Tabs.List>
          </Tabs>
        </Paper>
      )}
      {!result && <TableSkeleton rows={3} columns={3} />}
      {result && !result.success && (
        <ProblemAlert problem={{ ...problemFrom(result.error), title: "Mesh settings could not be read" }} onRetry={reload} />
      )}
      {blocked && tab !== "Settings" && (
        <Alert color={THEME_STATUS_COLOR.pending} role="status" icon={<IconAlertTriangle size={16} aria-hidden="true" />} title="Mesh details cannot be shown yet">
          <Stack gap={UI_SPACE.sm} align="flex-start">
            <Text size="sm">The mesh settings have not been saved. A PlatformAdmin fills them in once; the details appear after that.</Text>
            <AppButton compact onClick={() => setTab("Settings")}>Open Mesh Settings</AppButton>
          </Stack>
        </Alert>
      )}
      {tab === "Settings" && <MeshSettingsForm key={settings?.version ?? -1} settings={settings} controller={controller} token={token} onSaved={saved} />}
      {ready && tab === "Cluster" && <PanelGroup panels={CLUSTER_PANELS} {...body} />}
      {ready && tab === "Namespaces" && <MeshNamespaces {...body} />}
      {ready && tab === "Services" && <MeshServices {...body} />}
      {ready && tab === "Observability" && <><PanelGroup panels={OBSERVABILITY_PANELS} {...body} /><TraceLookup {...body} /></>}
    </Stack>
  );
}
