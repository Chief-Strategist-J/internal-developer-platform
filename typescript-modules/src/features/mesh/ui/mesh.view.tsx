"use client";

/**
 * Mesh view: renders state and dispatches actions.
 */
import { useState } from "react";
import { Button, Group, Select, Tabs, TextInput } from "@mantine/core";
import { SectionHeader } from "../../../shared/ui/section-header";
import type { MeshController } from "../controller/mesh.controller";
import { CLUSTER_PANELS, OBSERVABILITY_PANELS, WINDOW_MINUTES, type MeshPanel, type MeshTarget } from "../models/mesh.model";
import type { MeshState } from "../state/mesh.state";
import { MeshData } from "./mesh.data.view";
import { MeshNamespaces } from "./mesh.namespaces.view";
import { MeshServices } from "./mesh.services.view";

type Props = Readonly<{ state: MeshState; controller: MeshController; token: string }>;
type BodyProps = Readonly<{ controller: MeshController; target: MeshTarget; token: string }>;

const TABS = ["Cluster", "Namespaces", "Services", "Observability"];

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

export function MeshViewComponent({ state, controller, token }: Props) {
  const [target, setTarget] = useState(state.target);
  const [draft, setDraft] = useState(state.target.clusterId);
  const [tab, setTab] = useState(TABS[0]!);
  const choose = (next: MeshTarget) => { controller.choose(next); setTarget(next); };
  const body = { controller, target, token };
  return (
    <>
      <SectionHeader title="Mesh" subtitle="Istio status, namespaces, services and telemetry of the cluster" />
      <Group align="flex-end" my="sm">
        <TextInput label="Cluster ID" value={draft} onChange={(e) => setDraft(e.currentTarget.value.trim())} />
        <Select label="Time window (minutes)" data={WINDOW_MINUTES} value={target.minutes} onChange={(minutes) => minutes && choose({ ...target, minutes })} />
        <Button onClick={() => choose({ ...target, clusterId: draft })}>Load cluster</Button>
      </Group>
      <Tabs value={tab} onChange={(value) => value && setTab(value)} mb="sm">
        <Tabs.List>{TABS.map((name) => <Tabs.Tab key={name} value={name}>{name}</Tabs.Tab>)}</Tabs.List>
      </Tabs>
      {tab === "Cluster" && <PanelGroup panels={CLUSTER_PANELS} {...body} />}
      {tab === "Namespaces" && <MeshNamespaces {...body} />}
      {tab === "Services" && <MeshServices {...body} />}
      {tab === "Observability" && <><PanelGroup panels={OBSERVABILITY_PANELS} {...body} /><TraceLookup {...body} /></>}
    </>
  );
}
