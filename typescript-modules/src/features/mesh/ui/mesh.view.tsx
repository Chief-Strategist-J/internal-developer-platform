"use client";

/**
 * Mesh view: renders state and dispatches actions.
 */
import { useState } from "react";
import { Alert, Button, Group, Select, Tabs, TextInput } from "@mantine/core";
import { SectionHeader } from "../../../shared/ui/section-header";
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
    <>
      <Tabs value={active} onChange={(value) => value && setActive(value)} mb="sm">
        <Tabs.List>{panels.map((p) => <Tabs.Tab key={p.label} value={p.label}>{p.label}</Tabs.Tab>)}</Tabs.List>
      </Tabs>
      <MeshData id={`${active}:${target.clusterId}:${target.minutes}`} load={() => controller.load(panel, target, token)} />
    </>
  );
}

function TraceLookup({ controller, target, token }: BodyProps) {
  const [draft, setDraft] = useState("");
  const [traceId, setTraceId] = useState("");
  return (
    <>
      <Group align="flex-end" my="sm">
        <TextInput label="Trace ID" value={draft} onChange={(e) => setDraft(e.currentTarget.value.trim())} />
        <Button disabled={!draft} onClick={() => setTraceId(draft)}>Open trace</Button>
      </Group>
      {traceId && <MeshData id={`trace:${traceId}`} load={() => controller.trace({ ...target, traceId }, token)} />}
    </>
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
  const body = { controller, target: { ...target, minutes: target.minutes || (choices[0] ?? "") }, token };
  return (
    <>
      <SectionHeader title={only ? "Mesh observability" : "Mesh"} subtitle="Istio status, namespaces, services and telemetry of the cluster" />
      <Group align="flex-end" my="sm">
        <RefInput label="Cluster ID" value={draft} onChange={(e) => setDraft(e.currentTarget.value.trim())} />
        <Select label="Time window (minutes)" data={choices} value={body.target.minutes || null} onChange={(minutes) => minutes && choose({ ...target, minutes })} />
        <Button onClick={() => choose({ ...target, clusterId: draft })}>Load cluster</Button>
      </Group>
      {!only && (
        <Tabs value={tab} onChange={(value) => value && setTab(value)} mb="sm">
          <Tabs.List>{TABS.map((name) => <Tabs.Tab key={name} value={name}>{name}</Tabs.Tab>)}</Tabs.List>
        </Tabs>
      )}
      {settings && !settings.configured && tab !== "Settings" && (
        <Alert my="sm">Mesh settings are not saved yet. A PlatformAdmin saves them on the Settings tab; reads fail until then.</Alert>
      )}
      {tab === "Settings" && <MeshSettingsForm key={settings?.version ?? -1} settings={settings} controller={controller} token={token} onSaved={reload} />}
      {result && tab === "Cluster" && <PanelGroup panels={CLUSTER_PANELS} {...body} />}
      {tab === "Namespaces" && <MeshNamespaces {...body} />}
      {result && tab === "Services" && <MeshServices {...body} />}
      {result && tab === "Observability" && <><PanelGroup panels={OBSERVABILITY_PANELS} {...body} /><TraceLookup {...body} /></>}
    </>
  );
}
