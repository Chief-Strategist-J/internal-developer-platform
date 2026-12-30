"use client";

import { useEffect, useState } from "react";
import { Alert, Code, Grid, Group, Modal, ScrollArea, SimpleGrid, Stack, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppSwitch, AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { LabelWithHint } from "../../../shared/ui/info-hint";
import { NoticeAlert, type NoticeLike } from "../../../shared/ui/problem-alert";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import type { ClusterResult } from "../adapter/cluster-overview.adapter";
import type { DockerHostHttpAdapter } from "../adapter/docker-host.adapter";
import { DESCRIPTIONS } from "../constants/cluster-overview.constants";
import {
  CONNECT_TIMEOUT_DEFAULT_SECONDS, CONNECT_TIMEOUT_MAX_SECONDS, DOCKER_LOG_TAIL_DEFAULT, DOCKER_LOG_TAIL_MAX, DOCKER_PATTERNS, DOCKER_TEXT as T, IMAGE_TAG_DEFAULT, KILL_SIGNAL_DEFAULT, NETWORK_DRIVER_DEFAULT,
  RESTART_POLICY_DEFAULT, STOP_TIMEOUT_DEFAULT_SECONDS, STOP_TIMEOUT_MAX_SECONDS, ALIASES_MAX, VOLUME_DRIVER_DEFAULT
} from "../constants/docker-host.constants";
import { noticeOf, parseKeyValueLines, parseWords } from "../controller/cluster-management.helpers";
import {
  imageRefOf, isValidImageTag, labelLines, numberOrUndefined, omitEmpty, parseContainerEnv, parseLineList, parseMounts, parsePortMappings
} from "../controller/docker-host.helpers";
import {
  DOCKER_ENDPOINT_TYPES, KILL_SIGNALS, LOG_STREAMS, NETWORK_DRIVERS, RESTART_POLICIES,
  type AsyncOperationWire, type CreateContainerRequest, type CreateNetworkRequest, type CreateVolumeRequest, type DockerEndpointType, type DockerHostWire,
  type DockerNetworkWire, type DockerVolumeWire, type KillContainerRequest, type KillSignal, type LogLineWire, type LogStream, type NetworkDriver, type PullImageRequest,
  type RegisterDockerHostRequest, type RenameContainerRequest, type RestartPolicy, type StopContainerRequest, type UpdateDockerHostRequest
} from "../models/docker-host.model";
import { MapField, SaveDialog } from "./cluster-management.forms";

interface Base { api: DockerHostHttpAdapter; opened: boolean; onClose: () => void; onDone: () => void }
interface HostBase extends Base { hostId: string }

/** A multi-line field whose error names what that field's lines must look like (MapField's message is key=value only). */
const LinesField = ({ label, value, onChange, error }: { label: string; value: string; onChange: (v: string) => void; error?: string }) => (
  <AppTextarea label={label} minRows={2} autosize value={value} onChange={(e) => onChange(e.currentTarget.value)} error={error} />
);

/** Registers a host through POST /api/v1/docker/hosts. Only UNIX_SOCKET and TCP_TLS are offered; a TLS host needs the secret path of its client bundle. */
export function RegisterHostDialog({ api, opened, onClose, onDone }: Base) {
  const [name, setName] = useState("");
  const [type, setType] = useState<string | null>(DOCKER_ENDPOINT_TYPES[0]);
  const [address, setAddress] = useState("");
  const [secretPath, setSecretPath] = useState("");
  const [secretId, setSecretId] = useState("");
  const [labels, setLabels] = useState("");
  useEffect(() => { if (opened) { setName(""); setType(DOCKER_ENDPOINT_TYPES[0]); setAddress(""); setSecretPath(""); setSecretId(""); setLabels(""); } }, [opened]);
  const labelMap = parseKeyValueLines(labels);
  const tls = type === "TCP_TLS";
  const nameBad = name !== "" && !DOCKER_PATTERNS.hostName.test(name.trim());
  const complete = DOCKER_PATTERNS.hostName.test(name.trim()) && type !== null && address.trim() !== "" && labelMap !== null && (!tls || secretPath.trim() !== "");
  const body = (): RegisterDockerHostRequest => ({
    name: name.trim(), endpoint: { type: type as DockerEndpointType, address: address.trim() },
    ...(secretPath.trim() ? { credentialRef: omitEmpty({ path: secretPath.trim(), publicId: secretId.trim() }) as { path: string; publicId?: string } } : {}),
    ...(labelMap && Object.keys(labelMap).length ? { labels: labelMap } : {})
  });
  return (
    <SaveDialog opened={opened} size="lg" title={T.registerHost} hint={DESCRIPTIONS.dockerRegisterHost} complete={complete} submitLabel={T.create} onClose={onClose} onDone={onDone} submit={(key) => api.registerHost(body(), key)}>
      <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
        <AppTextInput label={T.fieldName} required data-autofocus value={name} error={nameBad ? T.invalidName : undefined} onChange={(e) => setName(e.currentTarget.value)} />
        <AppSelect label={T.fieldEndpointType} required data={[...DOCKER_ENDPOINT_TYPES]} value={type} onChange={setType} />
      </SimpleGrid>
      <AppTextInput label={T.fieldEndpointAddress} required value={address} onChange={(e) => setAddress(e.currentTarget.value)} />
      <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
        <AppTextInput label={T.fieldSecretPath} required={tls} description={tls && secretPath.trim() === "" ? T.tlsNeedsSecret : undefined} value={secretPath} onChange={(e) => setSecretPath(e.currentTarget.value)} />
        <AppTextInput label={T.fieldSecretId} value={secretId} onChange={(e) => setSecretId(e.currentTarget.value)} />
      </SimpleGrid>
      <MapField label={T.fieldLabels} value={labels} onChange={setLabels} error={labelMap === null} />
    </SaveDialog>
  );
}

/** PATCH with merge-patch semantics. If-Match is the ETag of a fresh read of the host, taken when the dialog opens. */
export function EditHostDialog({ api, host, opened, onClose, onDone }: Base & { host: DockerHostWire | null }) {
  const [name, setName] = useState("");
  const [labels, setLabels] = useState("");
  const [disabled, setDisabled] = useState(false);
  const [ifMatch, setIfMatch] = useState("");
  useEffect(() => {
    if (!opened || !host) return;
    setName(host.name); setLabels(labelLines(host.labels)); setDisabled(host.status === "DISABLED"); setIfMatch("");
    void api.host(host.id).then((res) => { if (res.ok && res.etag) setIfMatch(res.etag); });
  }, [opened, host, api]);
  const labelMap = parseKeyValueLines(labels);
  const body: UpdateDockerHostRequest = {
    ...(host && name.trim() !== host.name ? { name: name.trim() } : {}),
    ...(host && labelMap && labels.trim() !== labelLines(host.labels) && Object.keys(labelMap).length ? { labels: labelMap } : {}),
    ...(host && disabled !== (host.status === "DISABLED") ? { disabled } : {})
  };
  const nameBad = name !== "" && !DOCKER_PATTERNS.hostName.test(name.trim());
  return (
    <SaveDialog opened={opened} title={T.editHost} hint={DESCRIPTIONS.dockerEditHost} complete={host !== null && !nameBad && labelMap !== null && ifMatch.trim() !== "" && Object.keys(body).length > 0} onClose={onClose} onDone={onDone}
      submit={(key) => api.updateHost(host?.id ?? "", body, key, ifMatch.trim())}>
      <AppTextInput label={T.fieldName} data-autofocus value={name} error={nameBad ? T.invalidName : undefined} onChange={(e) => setName(e.currentTarget.value)} />
      <MapField label={T.fieldLabels} value={labels} onChange={setLabels} error={labelMap === null} />
      <AppSwitch label={T.fieldDisabled} checked={disabled} onChange={(e) => setDisabled(e.currentTarget.checked)} />
      <AppTextInput label={T.fieldVersion} required value={ifMatch} onChange={(e) => setIfMatch(e.currentTarget.value)} />
    </SaveDialog>
  );
}

/** Optional timeout of the connect check, 1..60 seconds. */
export function ConnectHostDialog({ opened, onClose, onDone, submit }: Omit<Base, "api"> & { submit: (timeoutSeconds: number | undefined, key: string) => Promise<ClusterResult<unknown>> }) {
  const [timeout, setTimeoutValue] = useState<number | string>(CONNECT_TIMEOUT_DEFAULT_SECONDS);
  useEffect(() => { if (opened) setTimeoutValue(CONNECT_TIMEOUT_DEFAULT_SECONDS); }, [opened]);
  return (
    <SaveDialog opened={opened} title={T.connect} hint={DESCRIPTIONS.dockerHosts} complete submitLabel={T.connect} onClose={onClose} onDone={onDone} submit={(key) => submit(numberOrUndefined(timeout), key)}>
      <AppNumberInput label={T.fieldTimeout} min={1} max={CONNECT_TIMEOUT_MAX_SECONDS} allowDecimal={false} value={timeout} onChange={setTimeoutValue} />
    </SaveDialog>
  );
}

/** POST containers. Privileged mode, host networking and bind mounts are not expressible on this API; registryId is not offered (the API answers 422). */
export function CreateContainerDialog({ api, hostId, opened, onClose, onDone }: HostBase) {
  const [name, setName] = useState("");
  const [repository, setRepository] = useState("");
  const [tag, setTag] = useState(IMAGE_TAG_DEFAULT);
  const [ports, setPorts] = useState("");
  const [env, setEnv] = useState("");
  const [cpu, setCpu] = useState("");
  const [memory, setMemory] = useState("");
  const [restart, setRestart] = useState<string | null>(RESTART_POLICY_DEFAULT);
  const [command, setCommand] = useState("");
  const [networks, setNetworks] = useState("");
  const [mounts, setMounts] = useState("");
  const [start, setStart] = useState(true);
  useEffect(() => {
    if (opened) { setName(""); setRepository(""); setTag(IMAGE_TAG_DEFAULT); setPorts(""); setEnv(""); setCpu(""); setMemory(""); setRestart(RESTART_POLICY_DEFAULT); setCommand(""); setNetworks(""); setMounts(""); setStart(true); }
  }, [opened]);
  const portList = parsePortMappings(ports);
  const envList = parseContainerEnv(env);
  const mountList = parseMounts(mounts);
  const complete = DOCKER_PATTERNS.objectName.test(name.trim()) && repository.trim() !== "" && isValidImageTag(tag) && portList !== null && envList !== null && mountList !== null;
  const body = (): CreateContainerRequest => ({
    name: name.trim(), image: imageRefOf(repository, tag), start, ...(restart ? { restartPolicy: restart as RestartPolicy } : {}),
    ...(portList?.length ? { ports: portList } : {}), ...(envList?.length ? { env: envList } : {}), ...(mountList?.length ? { mounts: mountList } : {}),
    ...(Object.keys(omitEmpty({ cpu: cpu.trim(), memory: memory.trim() })).length ? { resources: omitEmpty({ cpu: cpu.trim(), memory: memory.trim() }) } : {}),
    ...(parseWords(command) ? { command: parseWords(command) as string[] } : {}), ...(parseLineList(networks).length ? { networkIds: parseLineList(networks) } : {})
  });
  return (
    <SaveDialog opened={opened} size="lg" title={T.createContainer} hint={DESCRIPTIONS.dockerCreateContainer} complete={complete} submitLabel={T.create} onClose={onClose} onDone={onDone} submit={(key) => api.createContainer(hostId, body(), key)}>
      <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
        <AppTextInput label={T.fieldName} required data-autofocus value={name} error={name !== "" && !DOCKER_PATTERNS.objectName.test(name.trim()) ? T.invalidName : undefined} onChange={(e) => setName(e.currentTarget.value)} />
        <AppSelect label={T.fieldRestartPolicy} data={[...RESTART_POLICIES]} value={restart} onChange={setRestart} />
        <AppTextInput label={T.fieldImageRepository} required value={repository} onChange={(e) => setRepository(e.currentTarget.value)} />
        <AppTextInput label={T.fieldImageTag} value={tag} error={isValidImageTag(tag) ? undefined : T.invalidName} onChange={(e) => setTag(e.currentTarget.value)} />
        <AppTextInput label={T.fieldCpu} value={cpu} onChange={(e) => setCpu(e.currentTarget.value)} />
        <AppTextInput label={T.fieldMemory} value={memory} onChange={(e) => setMemory(e.currentTarget.value)} />
      </SimpleGrid>
      <AppTextInput label={T.fieldCommand} value={command} onChange={(e) => setCommand(e.currentTarget.value)} />
      <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
        <LinesField label={T.fieldPorts} value={ports} onChange={setPorts} error={portList === null ? T.invalidPorts : undefined} />
        <LinesField label={T.fieldEnv} value={env} onChange={setEnv} error={envList === null ? T.invalidEnv : undefined} />
        <LinesField label={T.fieldNetworks} value={networks} onChange={setNetworks} />
        <LinesField label={T.fieldMounts} value={mounts} onChange={setMounts} error={mountList === null ? T.invalidMounts : undefined} />
      </SimpleGrid>
      <AppSwitch label={T.fieldStart} checked={start} onChange={(e) => setStart(e.currentTarget.checked)} />
    </SaveDialog>
  );
}

/** Stop and restart share the body: an optional timeout, 0..600 seconds. */
export function TimeoutDialog({ opened, title, hint, onClose, onDone, submit }: Omit<Base, "api"> & { title: string; hint: string; submit: (body: StopContainerRequest, key: string) => Promise<ClusterResult<unknown>> }) {
  const [timeout, setTimeoutValue] = useState<number | string>(STOP_TIMEOUT_DEFAULT_SECONDS);
  useEffect(() => { if (opened) setTimeoutValue(STOP_TIMEOUT_DEFAULT_SECONDS); }, [opened]);
  return (
    <SaveDialog opened={opened} title={title} hint={hint} complete submitLabel={title} onClose={onClose} onDone={onDone} submit={(key) => submit(omitEmpty({ timeoutSeconds: numberOrUndefined(timeout) }), key)}>
      <AppNumberInput label={T.fieldTimeout} min={0} max={STOP_TIMEOUT_MAX_SECONDS} allowDecimal={false} value={timeout} onChange={setTimeoutValue} />
    </SaveDialog>
  );
}

export function KillDialog({ opened, onClose, onDone, submit }: Omit<Base, "api"> & { submit: (body: KillContainerRequest, key: string) => Promise<ClusterResult<unknown>> }) {
  const [signal, setSignal] = useState<string | null>(KILL_SIGNAL_DEFAULT);
  useEffect(() => { if (opened) setSignal(KILL_SIGNAL_DEFAULT); }, [opened]);
  return (
    <SaveDialog opened={opened} title={T.kill} hint={DESCRIPTIONS.dockerKill} complete={signal !== null} submitLabel={T.kill} onClose={onClose} onDone={onDone} submit={(key) => submit({ signal: signal as KillSignal }, key)}>
      <AppSelect label={T.fieldSignal} data={[...KILL_SIGNALS]} value={signal} onChange={setSignal} />
    </SaveDialog>
  );
}

export function RenameDialog({ opened, current, onClose, onDone, submit }: Omit<Base, "api"> & { current: string; submit: (body: RenameContainerRequest, key: string) => Promise<ClusterResult<unknown>> }) {
  const [name, setName] = useState("");
  useEffect(() => { if (opened) setName(current); }, [opened, current]);
  const valid = DOCKER_PATTERNS.objectName.test(name.trim());
  return (
    <SaveDialog opened={opened} title={T.rename} hint={DESCRIPTIONS.dockerRename} complete={valid && name.trim() !== current} onClose={onClose} onDone={onDone} submit={(key) => submit({ name: name.trim() }, key)}>
      <AppTextInput label={T.fieldNewName} required data-autofocus value={name} error={name !== "" && !valid ? T.invalidName : undefined} onChange={(e) => setName(e.currentTarget.value)} />
    </SaveDialog>
  );
}

interface LogsPage { items: LogLineWire[]; truncated: boolean; hasMore: boolean; nextCursor?: string }
const logText = (l: LogLineWire) => `${l.timestamp} ${l.stream ?? ""} ${l.message}`;

/** GET logs with since, tail and stream. `follow` is never sent: the API does not stream. */
export function ContainerLogsDialog({ api, hostId, container, onClose }: { api: DockerHostHttpAdapter; hostId: string; container: string | null; onClose: () => void }) {
  const [tail, setTail] = useState<number | string>(DOCKER_LOG_TAIL_DEFAULT);
  const [since, setSince] = useState("");
  const [stream, setStream] = useState<string | null>(null);
  const [logs, setLogs] = useState<LogsPage | null>(null);
  const [problem, setProblem] = useState<NoticeLike | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => { setLogs(null); setProblem(null); }, [container]);
  const load = async (cursor?: string) => {
    if (!container) return;
    setBusy(true);
    const res = await api.containerLogs(hostId, container, { since: since.trim(), tail: numberOrUndefined(tail), stream: stream as LogStream | null }, cursor);
    setBusy(false);
    if (!res.ok) { setProblem(noticeOf(res)); return; }
    setProblem(null);
    const page = res.data;
    setLogs({ items: cursor && logs ? [...logs.items, ...page.items] : page.items, truncated: page.truncated, hasMore: page.hasMore === true, nextCursor: page.nextCursor });
  };
  return (
    <Modal opened={container !== null} onClose={onClose} centered size="xl" title={<LabelWithHint label={`${T.logs}: ${container ?? ""}`} hint={DESCRIPTIONS.dockerContainerLogs} />} trapFocus closeOnEscape returnFocus>
      <Stack gap={UI_SPACE.lg}>
        <Text size="xs" c="dimmed">{T.logsNoFollow}</Text>
        <Grid gutter={UI_SPACE.lg} align="flex-end">
          <Grid.Col span={{ base: 12, sm: 3 }}>
            <AppNumberInput label={T.fieldTail} min={0} max={DOCKER_LOG_TAIL_MAX} allowDecimal={false} value={tail} onChange={setTail} />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 3 }}>
            <AppTextInput label={T.fieldSince} value={since} onChange={(e) => setSince(e.currentTarget.value)} />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 3 }}>
            <AppSelect label={T.fieldStream} clearable data={[...LOG_STREAMS]} value={stream} onChange={setStream} />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 3 }}>
            <AppButton fullWidth loading={busy} onClick={() => void load()}>{T.loadLogs}</AppButton>
          </Grid.Col>
        </Grid>
        {problem && <NoticeAlert notice={problem} />}
        {busy && logs === null && <TableSkeleton rows={3} columns={1} />}
        {logs?.truncated && <Alert color={THEME_STATUS_COLOR.pending} role="status">{T.logsTruncated}</Alert>}
        {logs !== null && (logs.items.length ? (
          <ScrollArea.Autosize mah={360} type="auto">
            <Code block className="tabular-nums" style={{ background: "var(--bg-terminal)", color: "var(--fg-terminal)", padding: UI_SPACE.lg }}>{logs.items.map(logText).join("\n")}</Code>
          </ScrollArea.Autosize>
        ) : <Text size="sm" c="dimmed">{T.noLogs}</Text>)}
        {logs?.hasMore && logs.nextCursor && <Group justify="flex-end" wrap="wrap"><AppButton compact intent="secondary" loading={busy} onClick={() => void load(logs.nextCursor)}>{T.loadMore}</AppButton></Group>}
        <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
          <AppButton intent="secondary" onClick={onClose}>{T.close}</AppButton>
        </Group>
      </Stack>
    </Modal>
  );
}

export function CreateNetworkDialog({ api, hostId, opened, onClose, onDone }: HostBase) {
  const [name, setName] = useState("");
  const [driver, setDriver] = useState<string | null>(NETWORK_DRIVER_DEFAULT);
  const [internal, setInternal] = useState(false);
  const [attachable, setAttachable] = useState(true);
  const [subnet, setSubnet] = useState("");
  const [gateway, setGateway] = useState("");
  const [labels, setLabels] = useState("");
  useEffect(() => { if (opened) { setName(""); setDriver(NETWORK_DRIVER_DEFAULT); setInternal(false); setAttachable(true); setSubnet(""); setGateway(""); setLabels(""); } }, [opened]);
  const labelMap = parseKeyValueLines(labels);
  const valid = DOCKER_PATTERNS.objectName.test(name.trim());
  const body = (): CreateNetworkRequest => ({
    name: name.trim(), internal, attachable, ...(driver ? { driver: driver as NetworkDriver } : {}),
    ...omitEmpty({ subnet: subnet.trim(), gateway: gateway.trim() }), ...(labelMap && Object.keys(labelMap).length ? { labels: labelMap } : {})
  });
  return (
    <SaveDialog opened={opened} size="lg" title={T.createNetwork} hint={DESCRIPTIONS.dockerCreateNetwork} complete={valid && labelMap !== null} submitLabel={T.create} onClose={onClose} onDone={onDone} submit={(key) => api.createNetwork(hostId, body(), key)}>
      <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
        <AppTextInput label={T.fieldName} required data-autofocus value={name} error={name !== "" && !valid ? T.invalidName : undefined} onChange={(e) => setName(e.currentTarget.value)} />
        <AppSelect label={T.fieldDriver} data={[...NETWORK_DRIVERS]} value={driver} onChange={setDriver} />
        <AppTextInput label={T.fieldSubnet} value={subnet} onChange={(e) => setSubnet(e.currentTarget.value)} />
        <AppTextInput label={T.fieldGateway} value={gateway} onChange={(e) => setGateway(e.currentTarget.value)} />
      </SimpleGrid>
      <Group gap={UI_SPACE.lg} wrap="wrap">
        <AppSwitch label={T.fieldInternal} checked={internal} onChange={(e) => setInternal(e.currentTarget.checked)} />
        <AppSwitch label={T.fieldAttachable} checked={attachable} onChange={(e) => setAttachable(e.currentTarget.checked)} />
      </Group>
      <MapField label={T.fieldLabels} value={labels} onChange={setLabels} error={labelMap === null} />
    </SaveDialog>
  );
}

export type NetworkAttachMode = "connect" | "disconnect";

/** Connect (container id plus aliases) or disconnect (container id plus force) one container of one network. */
export function NetworkAttachDialog({ api, hostId, network, mode, onClose, onDone }: Omit<HostBase, "opened"> & { network: Pick<DockerNetworkWire, "id" | "name" | "containers"> | null; mode: NetworkAttachMode }) {
  const [containerId, setContainerId] = useState("");
  const [aliases, setAliases] = useState("");
  const [force, setForce] = useState(false);
  useEffect(() => { if (network) { setContainerId(""); setAliases(""); setForce(false); } }, [network]);
  const [hostContainers, setHostContainers] = useState<{ value: string; label: string }[]>([]);
  const [listProblem, setListProblem] = useState("");
  useEffect(() => {
    if (!network || mode !== "connect") return;
    void api.containers(hostId).then((res) => {
      setListProblem(res.ok ? "" : res.problem);
      setHostContainers(res.ok ? res.data.items.map((c) => ({ value: c.id, label: c.name })) : []);
    });
  }, [api, hostId, network, mode]);
  const aliasList = parseLineList(aliases);
  const connecting = mode === "connect";
  const run = (key: string) => {
    if (!network) return Promise.resolve<ClusterResult<unknown>>({ ok: false, problem: T.requestFailed });
    const id = containerId.trim();
    return connecting
      ? api.connectNetwork(hostId, network.id, { containerId: id, ...(aliasList.length ? { aliases: aliasList } : {}) }, key)
      : api.disconnectNetwork(hostId, network.id, { containerId: id, force }, key);
  };
  return (
    <SaveDialog opened={network !== null} title={`${connecting ? T.connectNetwork : T.disconnectNetwork}: ${network?.name ?? ""}`} hint={DESCRIPTIONS.dockerNetworkAttach}
      complete={containerId.trim() !== "" && aliasList.length <= ALIASES_MAX} submitLabel={connecting ? T.connectNetwork : T.disconnectNetwork} onClose={onClose} onDone={onDone} submit={run}>
      <AppSelect searchable label={T.fieldContainerId} required data-autofocus value={containerId || null} onChange={(v) => setContainerId(v ?? "")}
        data={connecting ? hostContainers : (network?.containers ?? []).map((c) => ({ value: c.containerId, label: c.name ?? c.containerId }))}
        emptyMessage={connecting ? listProblem || T.noContainers : T.noAttachedContainers} />
      {connecting
        ? <LinesField label={T.fieldAliases} value={aliases} onChange={setAliases} />
        : <AppSwitch label={T.fieldForce} checked={force} onChange={(e) => setForce(e.currentTarget.checked)} />}
    </SaveDialog>
  );
}

export function CreateVolumeDialog({ api, hostId, opened, onClose, onDone }: HostBase) {
  const [name, setName] = useState("");
  const [driver, setDriver] = useState(VOLUME_DRIVER_DEFAULT);
  const [options, setOptions] = useState("");
  const [labels, setLabels] = useState("");
  useEffect(() => { if (opened) { setName(""); setDriver(VOLUME_DRIVER_DEFAULT); setOptions(""); setLabels(""); } }, [opened]);
  const optionMap = parseKeyValueLines(options);
  const labelMap = parseKeyValueLines(labels);
  const valid = DOCKER_PATTERNS.volumeName.test(name.trim());
  const body = (): CreateVolumeRequest => ({
    name: name.trim(), ...omitEmpty({ driver: driver.trim() }), ...(optionMap && Object.keys(optionMap).length ? { driverOptions: optionMap } : {}), ...(labelMap && Object.keys(labelMap).length ? { labels: labelMap } : {})
  });
  return (
    <SaveDialog opened={opened} title={T.createVolume} hint={DESCRIPTIONS.dockerCreateVolume} complete={valid && optionMap !== null && labelMap !== null} submitLabel={T.create} onClose={onClose} onDone={onDone} submit={(key) => api.createVolume(hostId, body(), key)}>
      <AppTextInput label={T.fieldName} required data-autofocus value={name} error={name !== "" && !valid ? T.invalidName : undefined} onChange={(e) => setName(e.currentTarget.value)} />
      <AppTextInput label={T.fieldDriver} value={driver} onChange={(e) => setDriver(e.currentTarget.value)} />
      <MapField label={T.fieldDriverOptions} value={options} onChange={setOptions} error={optionMap === null} />
      <MapField label={T.fieldLabels} value={labels} onChange={setLabels} error={labelMap === null} />
    </SaveDialog>
  );
}

/** DELETE volume: the exact name confirms, and the approval id (optional field) is what lifts 422 VOLUME_DELETION_NOT_APPROVED. */
export function DeleteVolumeDialog({ api, hostId, volume, onClose, onDone }: Omit<HostBase, "opened"> & { volume: Pick<DockerVolumeWire, "id" | "name"> | null }) {
  const [confirmName, setConfirmName] = useState("");
  const [approvalId, setApprovalId] = useState("");
  useEffect(() => { if (volume) { setConfirmName(""); setApprovalId(""); } }, [volume]);
  return (
    <SaveDialog opened={volume !== null} title={`${T.deleteVolume}: ${volume?.name ?? ""}`} hint={DESCRIPTIONS.dockerDeleteVolume} complete={volume !== null && confirmName === volume.name} submitLabel={T.deleteVolume} onClose={onClose} onDone={onDone}
      submit={(key) => api.deleteVolume(hostId, volume?.id ?? "", key, { confirmName, volumeDeletionApprovalId: approvalId.trim() })}>
      <Text size="sm" c="dimmed">{T.volumeApprovalNeeded}</Text>
      <AppTextInput label={T.fieldConfirmName} required data-autofocus value={confirmName} onChange={(e) => setConfirmName(e.currentTarget.value)} />
      <AppTextInput label={T.fieldApprovalId} value={approvalId} onChange={(e) => setApprovalId(e.currentTarget.value)} />
    </SaveDialog>
  );
}

/** POST images/pull. registryId is not offered (422). The 202 answer is the finished operation; `onOutcome` hands it to the list to show success or failure. */
export function PullImageDialog({ api, hostId, opened, onClose, onDone, onOutcome }: HostBase & { onOutcome: (op: AsyncOperationWire) => void }) {
  const [repository, setRepository] = useState("");
  const [tag, setTag] = useState(IMAGE_TAG_DEFAULT);
  const [platform, setPlatform] = useState("");
  useEffect(() => { if (opened) { setRepository(""); setTag(IMAGE_TAG_DEFAULT); setPlatform(""); } }, [opened]);
  const platformBad = platform.trim() !== "" && !DOCKER_PATTERNS.platform.test(platform.trim());
  const run = async (key: string) => {
    const body: PullImageRequest = { image: imageRefOf(repository, tag), ...omitEmpty({ platform: platform.trim() }) };
    const res = await api.pullImage(hostId, body, key);
    if (res.ok) onOutcome(res.data);
    return res;
  };
  return (
    <SaveDialog opened={opened} title={T.pullImage} hint={DESCRIPTIONS.dockerPullImage} complete={repository.trim() !== "" && isValidImageTag(tag) && !platformBad} submitLabel={T.pullImage} onClose={onClose} onDone={onDone} submit={run}>
      <AppTextInput label={T.fieldImageRepository} required data-autofocus value={repository} onChange={(e) => setRepository(e.currentTarget.value)} />
      <AppTextInput label={T.fieldImageTag} value={tag} error={isValidImageTag(tag) ? undefined : T.invalidName} onChange={(e) => setTag(e.currentTarget.value)} />
      <AppTextInput label={T.fieldPlatform} value={platform} error={platformBad ? T.invalidName : undefined} onChange={(e) => setPlatform(e.currentTarget.value)} />
    </SaveDialog>
  );
}
