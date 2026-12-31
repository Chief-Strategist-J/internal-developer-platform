"use client";

import React, { useMemo, useState } from "react";
import { Alert, Badge, Group, Stack, Tabs, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { LabelWithHint } from "../../../shared/ui/info-hint";
import { DockerHostHttpAdapter } from "../adapter/docker-host.adapter";
import { DESCRIPTIONS, type DescriptionKey } from "../constants/cluster-overview.constants";
import { DOCKER_COLUMNS as C, DOCKER_STATUS_TONES, DOCKER_TABS, DOCKER_TEXT as T } from "../constants/docker-host.constants";
import { itemsOf } from "../controller/cluster-management.helpers";
import { formatBytes, labelsText } from "../controller/cluster-overview.helpers";
import { imageText, isConnected, portText, pullOutcome } from "../controller/docker-host.helpers";
import {
  CONTAINER_STATES, DOCKER_HOST_STATUSES, DOCKER_STATUS_NOT_CONFIGURED,
  type AsyncOperationWire, type DockerContainerWire, type DockerHostWire, type DockerNetworkWire, type DockerVolumeWire, type HostImageWire, type ListPageWire
} from "../models/docker-host.model";
import { ListPanel, nameCell, useActions, type RowAction } from "./cluster-management.tab";
import { ViewerDialog, type ViewerSpec } from "./cluster-management.forms";
import { useResource } from "./cluster-overview.resource";
import {
  ConnectHostDialog, ContainerLogsDialog, CreateContainerDialog, CreateNetworkDialog, CreateVolumeDialog, DeleteVolumeDialog, EditHostDialog, KillDialog, NetworkAttachDialog,
  PullImageDialog, RegisterHostDialog, RenameDialog, TimeoutDialog, type NetworkAttachMode
} from "./docker-host.forms";
import { DockerSettingsPanel } from "./docker-host.settings";

interface Common { api: DockerHostHttpAdapter; viewer: (v: ViewerSpec) => void }
interface HostCommon extends Common { host: DockerHostWire }

const none = (v: string | undefined) => (v ? v : T.none);
const statusBadge = (s: string) => (s ? <Badge size="sm" variant="light" color={DOCKER_STATUS_TONES[s] ?? "gray"}>{s}</Badge> : T.none);
const show = (c: Common, title: string, hint: DescriptionKey, load: ViewerSpec["load"]): RowAction => ({ label: title, run: () => c.viewer({ title, hint: DESCRIPTIONS[hint], load }) });
const create = (label: string, open: () => void) => <AppButton compact onClick={open}>{label}</AppButton>;

/** Hosts: GET/POST /api/v1/docker/hosts and the host-level reads, connect, edit and delete. */
function HostsPanel(c: Common & { version: number; onChanged: () => void; onManage: (id: string) => void; onConnect: (id: string) => void }) {
  const { api, version, onChanged, onManage, onConnect } = c;
  const act = useActions(onChanged);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<DockerHostWire | null>(null);
  const [statusFilter, setStatusFilter] = useState<string | null>(null);
  const [label, setLabel] = useState("");
  // Delete needs If-Match: a fresh read gives the ETag, then the delete sends it.
  const remove = (h: DockerHostWire) => void act.run(async (key) => {
    const current = await api.host(h.id);
    return current.ok ? api.deleteHost(h.id, key, current.etag ?? "") : current;
  });
  return (
    <>
      <ListPanel<DockerHostWire> title={T.hostLabel} hint="dockerHosts" load={(cur) => api.hosts({ status: statusFilter, label: label.trim() }, cur)} loadKey={`dh|${statusFilter}|${label}|${version}`} rowKey={(h) => h.id} banner={act.banner}
        header={() => (
          <>
            <AppSelect aria-label={T.statusFilter} placeholder={T.statusFilter} clearable w={{ base: "100%", sm: 160 }} data={[...DOCKER_HOST_STATUSES]} value={statusFilter} onChange={setStatusFilter} />
            <AppTextInput aria-label={T.labelFilter} placeholder={T.labelFilter} w={{ base: "100%", sm: 200 }} value={label} onChange={(e) => setLabel(e.currentTarget.value)} />
            {create(T.registerHost, () => setCreating(true))}
          </>
        )}
        columns={[
          { header: C.name, cell: (h) => nameCell({ name: h.name }) }, { header: C.status, cell: (h) => statusBadge(h.status) }, { header: C.endpoint, cell: (h) => `${h.endpoint.type} ${h.endpoint.address}` },
          { header: C.engine, cell: (h) => none(h.engine?.engineVersion) }, { header: C.labels, cell: (h) => <Text size="xs">{labelsText(h.labels)}</Text> },
          { header: C.lastConnected, cell: (h) => none(h.lastConnectedAt) }, { header: C.version, align: "right", cell: (h) => String(h.version) }
        ]}
        actionsFor={(h) => [
          { label: T.manage, run: () => onManage(h.id) },
          show(c, T.details, "dockerHostDetail", () => api.host(h.id)), show(c, T.info, "dockerHostInfo", () => api.hostInfo(h.id)), show(c, T.version, "dockerHostVersion", () => api.hostVersion(h.id)),
          show(c, T.stats, "dockerHostStats", () => api.hostStats(h.id)), show(c, T.ping, "dockerHostPing", () => api.pingHost(h.id)),
          show(c, T.diskUsage, "dockerHostDiskUsage", () => api.hostDiskUsage(h.id)), show(c, T.events, "dockerHostEvents", () => api.hostEvents(h.id)),
          { label: T.connect, run: () => onConnect(h.id) }, { label: T.editHost, run: () => setEditing(h) },
          { label: T.deleteHost, danger: true, confirm: T.deleteHostConfirm, run: () => remove(h) }
        ]} />
      <RegisterHostDialog api={api} opened={creating} onClose={() => setCreating(false)} onDone={onChanged} />
      <EditHostDialog api={api} host={editing} opened={editing !== null} onClose={() => setEditing(null)} onDone={onChanged} />
    </>
  );
}

type TimeoutMode = "stop" | "restart";

function ContainersPanel(c: HostCommon) {
  const { api, host } = c;
  const [key, setKey] = useState(0);
  const bump = () => setKey((k) => k + 1);
  const act = useActions(bump);
  const [state, setState] = useState<string | null>(null);
  const [appId, setAppId] = useState("");
  const [creating, setCreating] = useState(false);
  const [logs, setLogs] = useState<string | null>(null);
  const [timeoutFor, setTimeoutFor] = useState<{ id: string; mode: TimeoutMode } | null>(null);
  const [killing, setKilling] = useState<string | null>(null);
  const [renaming, setRenaming] = useState<DockerContainerWire | null>(null);
  return (
    <>
      <ListPanel<DockerContainerWire> title={T.containersTitle} hint="dockerContainers" load={(cur) => api.containers(host.id, { state, appId: appId.trim() }, cur)} loadKey={`dc|${host.id}|${state}|${appId}|${key}`} rowKey={(r) => r.id} banner={act.banner}
        header={() => (
          <>
            <AppSelect aria-label={T.stateFilter} placeholder={T.stateFilter} clearable w={{ base: "100%", sm: 160 }} data={[...CONTAINER_STATES]} value={state} onChange={setState} />
            <AppTextInput aria-label={T.appFilter} placeholder={T.appFilter} w={{ base: "100%", sm: 200 }} value={appId} onChange={(e) => setAppId(e.currentTarget.value)} />
            {create(T.createContainer, () => setCreating(true))}
          </>
        )}
        columns={[
          { header: C.name, cell: (r) => nameCell({ name: r.name }) }, { header: C.image, cell: (r) => imageText(r.image) },
          { header: C.state, cell: (r) => <>{statusBadge(r.state)}{r.statusText && <Text size="xs" c="dimmed">{r.statusText}</Text>}</> },
          { header: C.health, cell: (r) => (r.health ? statusBadge(r.health) : T.none) }, { header: C.ports, cell: (r) => portText(r.ports) || T.none },
          { header: C.networks, cell: (r) => (r.networks?.length ? r.networks.map((n) => n.name ?? n.networkId).join(", ") : T.none) }, { header: C.created, cell: (r) => r.createdAt }
        ]}
        actionsFor={(r) => [
          show(c, T.details, "dockerContainers", () => api.container(host.id, r.id)), show(c, T.inspect, "dockerContainerInspect", () => api.inspectContainer(host.id, r.id)),
          show(c, T.stats, "dockerContainerStats", () => api.containerStats(host.id, r.id)), show(c, T.top, "dockerContainerTop", () => api.containerTop(host.id, r.id)),
          show(c, T.changes, "dockerContainerChanges", () => api.containerChanges(host.id, r.id)),
          { label: T.logs, run: () => setLogs(r.id) },
          { label: T.start, run: () => void act.run((k) => api.startContainer(host.id, r.id, k)) },
          { label: T.stop, run: () => setTimeoutFor({ id: r.id, mode: "stop" }) }, { label: T.restart, run: () => setTimeoutFor({ id: r.id, mode: "restart" }) },
          { label: T.kill, danger: true, confirm: T.killConfirm, run: () => setKilling(r.id) }, { label: T.rename, run: () => setRenaming(r) },
          { label: T.deleteLabel, danger: true, confirm: T.deleteContainerConfirm, run: () => void act.run((k) => api.deleteContainer(host.id, r.id, k)) },
          { label: T.forceDelete, danger: true, confirm: T.forceDeleteContainerConfirm, run: () => void act.run((k) => api.deleteContainer(host.id, r.id, k, true)) }
        ]} />
      <CreateContainerDialog api={api} hostId={host.id} opened={creating} onClose={() => setCreating(false)} onDone={bump} />
      <ContainerLogsDialog api={api} hostId={host.id} container={logs} onClose={() => setLogs(null)} />
      <TimeoutDialog opened={timeoutFor !== null} title={timeoutFor?.mode === "restart" ? T.restart : T.stop} hint={DESCRIPTIONS.dockerStop} onClose={() => setTimeoutFor(null)} onDone={bump}
        submit={(body, k) => (timeoutFor?.mode === "restart" ? api.restartContainer(host.id, timeoutFor.id, body, k) : api.stopContainer(host.id, timeoutFor?.id ?? "", body, k))} />
      <KillDialog opened={killing !== null} onClose={() => setKilling(null)} onDone={bump} submit={(body, k) => api.killContainer(host.id, killing ?? "", body, k)} />
      <RenameDialog opened={renaming !== null} current={renaming?.name ?? ""} onClose={() => setRenaming(null)} onDone={bump} submit={(body, k) => api.renameContainer(host.id, renaming?.id ?? "", body, k)} />
    </>
  );
}

function NetworksPanel(c: HostCommon) {
  const { api, host } = c;
  const [key, setKey] = useState(0);
  const bump = () => setKey((k) => k + 1);
  const act = useActions(bump);
  const [creating, setCreating] = useState(false);
  const [attach, setAttach] = useState<{ network: DockerNetworkWire; mode: NetworkAttachMode } | null>(null);
  return (
    <>
      <ListPanel<DockerNetworkWire> title={T.networksTitle} hint="dockerNetworks" load={(cur) => api.networks(host.id, cur)} loadKey={`dn|${host.id}|${key}`} rowKey={(n) => n.id} banner={act.banner}
        header={() => create(T.createNetwork, () => setCreating(true))}
        columns={[
          { header: C.name, cell: (n) => nameCell({ name: n.name }) }, { header: C.driver, cell: (n) => n.driver }, { header: C.scope, cell: (n) => none(n.scope) },
          { header: C.subnet, cell: (n) => none(n.subnet) }, { header: C.gateway, cell: (n) => none(n.gateway) },
          { header: C.flags, cell: (n) => [n.internal ? T.fieldInternal : "", n.attachable ? T.fieldAttachable : ""].filter(Boolean).join(", ") || T.none },
          { header: C.containers, align: "right", cell: (n) => String(n.containers?.length ?? 0) }, { header: C.created, cell: (n) => n.createdAt }
        ]}
        actionsFor={(n) => [
          show(c, T.details, "dockerNetworks", () => api.network(host.id, n.id)),
          { label: T.connectNetwork, run: () => setAttach({ network: n, mode: "connect" }) }, { label: T.disconnectNetwork, run: () => setAttach({ network: n, mode: "disconnect" }) },
          { label: T.deleteLabel, danger: true, confirm: T.deleteNetworkConfirm, run: () => void act.run((k) => api.deleteNetwork(host.id, n.id, k)) }
        ]} />
      <CreateNetworkDialog api={api} hostId={host.id} opened={creating} onClose={() => setCreating(false)} onDone={bump} />
      <NetworkAttachDialog api={api} hostId={host.id} network={attach?.network ?? null} mode={attach?.mode ?? "connect"} onClose={() => setAttach(null)} onDone={bump} />
    </>
  );
}

function VolumesPanel(c: HostCommon) {
  const { api, host } = c;
  const [key, setKey] = useState(0);
  const bump = () => setKey((k) => k + 1);
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState<DockerVolumeWire | null>(null);
  return (
    <>
      <ListPanel<DockerVolumeWire> title={T.volumesTitle} hint="dockerVolumes" load={(cur) => api.volumes(host.id, cur)} loadKey={`dv|${host.id}|${key}`} rowKey={(v) => v.id}
        header={() => create(T.createVolume, () => setCreating(true))}
        columns={[
          { header: C.name, cell: (v) => nameCell({ name: v.name }) }, { header: C.driver, cell: (v) => v.driver },
          { header: C.size, align: "right", cell: (v) => (v.sizeBytes === undefined ? T.none : formatBytes(v.sizeBytes)) },
          { header: C.inUse, cell: (v) => (v.inUseByContainerIds?.length ? v.inUseByContainerIds.join(", ") : T.none) },
          { header: C.retained, cell: (v) => (v.retained ? T.yes : T.no) }, { header: C.created, cell: (v) => v.createdAt }
        ]}
        actionsFor={(v) => [
          show(c, T.details, "dockerVolumes", () => api.volume(host.id, v.id)),
          { label: T.deleteVolume, danger: true, run: () => setDeleting(v) }
        ]} />
      <CreateVolumeDialog api={api} hostId={host.id} opened={creating} onClose={() => setCreating(false)} onDone={bump} />
      <DeleteVolumeDialog api={api} hostId={host.id} volume={deleting} onClose={() => setDeleting(null)} onDone={bump} />
    </>
  );
}

function ImagesPanel(c: HostCommon) {
  const { api, host } = c;
  const [key, setKey] = useState(0);
  const bump = () => setKey((k) => k + 1);
  const act = useActions(bump);
  const [pulling, setPulling] = useState(false);
  const [outcome, setOutcome] = useState<AsyncOperationWire | null>(null);
  const result = outcome ? pullOutcome(outcome) : null;
  const pullBanner = result && (
    <Alert color={result.ok ? "green" : "red"} role={result.ok ? "status" : "alert"}>
      <Text size="sm" fw={600}>{result.ok ? T.pullSucceeded : T.pullFailed}</Text>
      <Text size="sm">{outcome?.resource.id} {result.status}{result.detail ? `: ${result.detail}` : ""}</Text>
    </Alert>
  );
  return (
    <>
      <ListPanel<HostImageWire> title={T.imagesTitle} hint="dockerImages" load={(cur) => api.images(host.id, cur)} loadKey={`di|${host.id}|${key}`} rowKey={(i) => i.id}
        banner={<>{act.banner}{pullBanner}</>}
        header={() => create(T.pullImage, () => setPulling(true))}
        columns={[
          { header: C.tags, cell: (i) => (i.repoTags.length ? i.repoTags.join(", ") : T.none) }, { header: C.id, cell: (i) => <Text size="xs">{i.id}</Text> },
          { header: C.size, align: "right", cell: (i) => formatBytes(i.sizeBytes) }, { header: C.usedBy, align: "right", cell: (i) => String(i.containerCount ?? 0) }, { header: C.created, cell: (i) => i.createdAt }
        ]}
        actionsFor={(i) => [
          show(c, T.details, "dockerImageDetail", () => api.image(host.id, i.id)),
          { label: T.deleteLabel, danger: true, confirm: T.deleteImageConfirm, run: () => void act.run((k) => api.deleteImage(host.id, i.id, k)) },
          { label: T.forceDelete, danger: true, confirm: T.forceDeleteImageConfirm, run: () => void act.run((k) => api.deleteImage(host.id, i.id, k, true)) }
        ]} />
      <PullImageDialog api={api} hostId={host.id} opened={pulling} onClose={() => setPulling(false)} onDone={bump} onOutcome={setOutcome} />
    </>
  );
}

/** Host-scoped panels need a CONNECTED host: otherwise the API answers 409, so Connect is offered first. */
function HostGate({ host, onConnect, children }: { host: DockerHostWire | null; onConnect: (id: string) => void; children: (host: DockerHostWire) => React.ReactNode }) {
  if (!host) return <Alert variant="light" color="gray">{T.pickHost}</Alert>;
  if (!isConnected(host)) {
    return (
      <Alert color="yellow" title={T.notConnectedTitle} role="alert">
        <Stack gap={8}>
          <Text size="sm">{T.notConnected}</Text>
          <Group><AppButton compact onClick={() => onConnect(host.id)}>{T.connect}</AppButton></Group>
        </Stack>
      </Alert>
    );
  }
  return <>{children(host)}</>;
}

/** Manages Docker hosts through /api/v1/docker/hosts. Panels mount only while their tab is active. */
export function DockerHostTab({ baseUrl, token }: { baseUrl: string; token: string }) {
  const api = useMemo(() => new DockerHostHttpAdapter(baseUrl, token), [baseUrl, token]);
  const [tab, setTab] = useState<string>(DOCKER_TABS[0].id);
  const [hostId, setHostId] = useState<string | null>(null);
  const [version, setVersion] = useState(0);
  const [connecting, setConnecting] = useState<string | null>(null);
  const [viewing, setViewing] = useState<ViewerSpec | null>(null);
  const hosts = useResource<ListPageWire<DockerHostWire>>((cursor) => api.hosts({}, cursor), false, `${token}|${version}`);
  const bump = () => setVersion((v) => v + 1);
  const items = itemsOf(hosts.data);
  const host = items.find((h) => h.id === hostId) ?? null;
  const common: Common = { api, viewer: setViewing };
  // 503: the server's Docker config is incomplete, so nothing below can work yet.
  if (hosts.notice?.status === DOCKER_STATUS_NOT_CONFIGURED) {
    return (
      <Stack gap={8}>
        <Alert color="yellow" title={T.notConfiguredTitle} role="alert">{T.notConfigured}</Alert>
        <Group><AppButton compact intent="secondary" loading={hosts.loading} onClick={hosts.reload}>{T.refresh}</AppButton></Group>
      </Stack>
    );
  }
  return (
    <Stack gap={16}>
      <AppSelect searchable clearable w={{ base: "100%", sm: 360 }} label={<LabelWithHint label={T.hostLabel} hint={DESCRIPTIONS.dockerHostPicker} />} placeholder={T.hostPlaceholder} value={hostId}
        nothingFoundMessage={T.noHosts} data={items.map((h) => ({ value: h.id, label: `${h.name} (${h.status})` }))} onChange={setHostId} />
      <Tabs value={tab} onChange={(v) => v && setTab(v)} keepMounted={false}>
        <Tabs.List className="portal-tabs-list" aria-label={DESCRIPTIONS.dockerTabs}>{DOCKER_TABS.map((t) => <Tabs.Tab key={t.id} value={t.id}>{t.label}</Tabs.Tab>)}</Tabs.List>
        <Tabs.Panel value="hosts" pt={16}><HostsPanel {...common} version={version} onChanged={bump} onConnect={setConnecting} onManage={(id) => { setHostId(id); setTab("containers"); }} /></Tabs.Panel>
        <Tabs.Panel value="containers" pt={16}><HostGate host={host} onConnect={setConnecting}>{(h) => <ContainersPanel {...common} host={h} />}</HostGate></Tabs.Panel>
        <Tabs.Panel value="networks" pt={16}><HostGate host={host} onConnect={setConnecting}>{(h) => <NetworksPanel {...common} host={h} />}</HostGate></Tabs.Panel>
        <Tabs.Panel value="volumes" pt={16}><HostGate host={host} onConnect={setConnecting}>{(h) => <VolumesPanel {...common} host={h} />}</HostGate></Tabs.Panel>
        <Tabs.Panel value="settings" pt={16}><DockerSettingsPanel api={api} /></Tabs.Panel>
        <Tabs.Panel value="images" pt={16}><HostGate host={host} onConnect={setConnecting}>{(h) => <ImagesPanel {...common} host={h} />}</HostGate></Tabs.Panel>
      </Tabs>
      <ConnectHostDialog opened={connecting !== null} onClose={() => setConnecting(null)} onDone={bump} submit={(timeoutSeconds, key) => api.connectHost(connecting ?? "", key, timeoutSeconds === undefined ? undefined : { timeoutSeconds })} />
      <ViewerDialog view={viewing} onClose={() => setViewing(null)} />
    </Stack>
  );
}
