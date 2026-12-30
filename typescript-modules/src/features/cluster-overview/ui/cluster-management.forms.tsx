"use client";

import { FormPage } from "../../../shared/ui/form-page";
import { FIELD_RULES } from "../../../shared/field-rules";
import React, { useEffect, useRef, useState } from "react";
import { Alert, Badge, Code, Group, type MantineSize, Modal, Paper, ScrollArea, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppSwitch, AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { AppTextInput as PlainTextInput } from "../../../shared/ui/inputs/fields";
import { LabelWithHint } from "../../../shared/ui/info-hint";
import { RegionInput } from "../../../shared/ui/inputs/region-input";
import { NoticeAlert, type NoticeLike } from "../../../shared/ui/problem-alert";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import type { ClusterResult } from "../adapter/cluster-overview.adapter";
import type { ClusterManagementHttpAdapter } from "../adapter/cluster-management.adapter";
import { LOG_TAIL_DEFAULT, LOG_TAIL_MAX, MANAGE_TEXT as T, RELEASE_CHANNELS, REGISTER_DEFAULT_LOCATION, REPLICAS_MAX, SECRET_TYPE_DEFAULT, WORKLOAD_DEFAULT_REPLICAS } from "../constants/cluster-management.constants";
import { ACCESS_MODES, DESCRIPTIONS, STATUS_TONES, TEXT, type Tone } from "../constants/cluster-overview.constants";
import { itemsOf, noticeOf, parseEnvLines, parseKeyValueLines, parsePortLines, parseWords, stripSecretValues, toCreateResult } from "../controller/cluster-management.helpers";
import { SERVICE_TYPES, WORKLOAD_MANAGED_KINDS, type ClusterWire, type ContainerWire, type DrainNodeRequest, type EnvVarRef, type PodExecRequest, type PodLogsWire, type PodRef, type RollbackWorkloadRequest, type ServiceType, type StorageClassWire, type UpdateClusterWorkloadRequest, type UpdateConfigMapRequest, type UpdateServiceRequest, type UpdateNamespaceRequest, type WorkloadManagedKind, type WorkloadWire } from "../models/cluster-management.model";
import { buildGkeClusterSpec, type ReleaseChannel, type SelfServiceProvisioningHttpAdapter } from "../../self-service-provisioning/adapter/self-service-provisioning.adapter";
import { DryRunDialog } from "./cluster-overview.dialogs";

const KEY_ACRONYMS = /\b(id|ip|ips|url|urls|uri|tls|dns|cpu|cidr|os|tty|kms|etag)\b/g;
const MAX_STRUCTURED_DEPTH = 6;
const isPrimitive = (v: unknown): v is string | number | boolean | null | undefined => v === null || v === undefined || typeof v === "string" || typeof v === "number" || typeof v === "boolean";
const isPlainRecord = (v: unknown): v is Record<string, unknown> => Boolean(v) && typeof v === "object" && !Array.isArray(v);

/** Formats camelCase and snake_case API keys into readable labels while preserving Kubernetes label/annotation keys. */
export function formatStructuredKey(key: string): string {
  if (key.includes("/") || key.includes(".")) return key;
  const spaced = key.replace(/([a-z0-9])([A-Z])/g, "$1 $2").replace(/[_-]+/g, " ").trim().toLowerCase();
  if (!spaced) return key;
  const withAcronyms = spaced.replace(KEY_ACRONYMS, (w) => w.toUpperCase());
  return withAcronyms.charAt(0).toUpperCase() + withAcronyms.slice(1);
}

function statusBadgeTone(fieldKey: string, value: string): Tone | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  if (/(status|phase|state|health|condition|outcome|result)$/i.test(fieldKey)) {
    if (Object.prototype.hasOwnProperty.call(STATUS_TONES, trimmed)) return STATUS_TONES[trimmed] ?? "gray";
    if (/^(healthy|active|ready|running|succeeded|bound|available|true|ok|passed|connected)$/i.test(trimmed)) return "green";
    if (/^(degraded|pending|terminating|warning|released|provisioning|unknown)$/i.test(trimmed)) return "yellow";
    if (/^(unreachable|failed|error|lost|false|cordoned|denied|rejected)$/i.test(trimmed)) return "red";
    return "gray";
  }
  if (/type$/i.test(fieldKey) && Object.prototype.hasOwnProperty.call(STATUS_TONES, trimmed)) {
    return STATUS_TONES[trimmed] ?? null;
  }
  return null;
}

function itemLabel(item: unknown, parentKey: string, index: number): string {
  if (isPlainRecord(item)) {
    for (const candidate of ["name", "kind", "type", "groupVersion", "id"]) {
      const v = item[candidate];
      if (typeof v === "string" && v.trim()) return v.trim();
    }
  }
  const base = parentKey ? formatStructuredKey(parentKey) : "Item";
  return `${base} #${index + 1}`;
}

const SECTION_LABEL_STYLE: React.CSSProperties = {
  fontSize: "11px",
  fontWeight: 500,
  letterSpacing: "0.05em",
  textTransform: "uppercase",
  color: "var(--text-muted)"
};

function FormSection({ title, first = false, children }: { title: string; first?: boolean; children: React.ReactNode }) {
  return (
    <Stack gap={UI_SPACE.sm} pt={first ? 0 : UI_SPACE.lg} style={first ? undefined : { borderTop: "1px solid var(--border-subtle)" }}>
      <Text style={SECTION_LABEL_STYLE}>{title}</Text>
      {children}
    </Stack>
  );
}

function StructuredValue({ fieldKey, value, depth }: { fieldKey: string; value: unknown; depth: number }) {
  if (depth >= MAX_STRUCTURED_DEPTH) {
    return <Text size="sm" style={{ overflowWrap: "anywhere" }}>{value === null || value === undefined || value === "" ? TEXT.emptyValue : String(value)}</Text>;
  }
  if (value === null || value === undefined || value === "") {
    return <Text size="sm" c="dimmed">{TEXT.emptyValue}</Text>;
  }
  if (typeof value === "boolean") {
    return <Badge size="sm" variant="light" color={value ? "green" : "gray"}>{value ? TEXT.yes : TEXT.no}</Badge>;
  }
  if (typeof value === "number") {
    return <Text size="sm" className="tabular-nums">{String(value)}</Text>;
  }
  if (typeof value === "string") {
    const tone = statusBadgeTone(fieldKey, value);
    if (tone) return <Badge size="sm" variant="light" color={tone}>{value}</Badge>;
    return <Text size="sm" style={{ whiteSpace: value.includes("\n") ? "pre-wrap" : undefined, overflowWrap: "anywhere" }}>{value}</Text>;
  }
  if (Array.isArray(value)) {
    if (value.length === 0) return <Text size="sm" c="dimmed">{TEXT.none}</Text>;
    if (value.every(isPrimitive)) {
      return (
        <Group gap={4} wrap="wrap">
          {value.map((item, idx) => (
            <Badge key={idx} size="sm" variant="light" color={typeof item === "boolean" ? (item ? "green" : "gray") : "gray"}>
              {typeof item === "boolean" ? (item ? TEXT.yes : TEXT.no) : item === null || item === undefined || item === "" ? TEXT.emptyValue : String(item)}
            </Badge>
          ))}
        </Group>
      );
    }
    return (
      <Stack gap={UI_SPACE.sm}>
        {value.map((item, idx) => (
          <Paper key={idx} withBorder p={UI_SPACE.lg} radius="md" bg="var(--bg-surface)">
            <Stack gap={UI_SPACE.sm}>
              <Text style={SECTION_LABEL_STYLE}>{itemLabel(item, fieldKey, idx)}</Text>
              <StructuredValue fieldKey={fieldKey} value={item} depth={depth + 1} />
            </Stack>
          </Paper>
        ))}
      </Stack>
    );
  }
  if (isPlainRecord(value)) {
    const entries = Object.entries(value);
    if (entries.length === 0) return <Text size="sm" c="dimmed">{TEXT.none}</Text>;
    const flatEntries = entries.filter(([, v]) => isPrimitive(v) || (Array.isArray(v) && v.every(isPrimitive)));
    const nestedEntries = entries.filter(([, v]) => !isPrimitive(v) && !(Array.isArray(v) && v.every(isPrimitive)));
    return (
      <Stack gap={UI_SPACE.lg}>
        {flatEntries.length > 0 && (
          <Table.ScrollContainer minWidth={320}>
            <Table stickyHeader={false}>
              <Table.Tbody>
                {flatEntries.map(([k, v]) => (
                  <Table.Tr key={k}>
                    <Table.Th
                      scope="row"
                      w="36%"
                      style={{
                        whiteSpace: "normal",
                        textTransform: "none",
                        letterSpacing: "normal",
                        fontSize: "12px",
                        fontWeight: 500,
                        color: "var(--text-secondary)",
                        backgroundColor: "var(--bg-surface-elevated)",
                        overflowWrap: "anywhere"
                      }}
                    >
                      {formatStructuredKey(k)}
                    </Table.Th>
                    <Table.Td><StructuredValue fieldKey={k} value={v} depth={depth + 1} /></Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
        {nestedEntries.map(([k, v]) => (
          <Paper key={k} withBorder p={UI_SPACE.lg} radius="md" bg="var(--bg-surface-elevated)">
            <Stack gap={UI_SPACE.sm}>
              <Text style={SECTION_LABEL_STYLE}>{formatStructuredKey(k)}</Text>
              <StructuredValue fieldKey={k} value={v} depth={depth + 1} />
            </Stack>
          </Paper>
        ))}
      </Stack>
    );
  }
  return <Text size="sm" style={{ overflowWrap: "anywhere" }}>{String(value)}</Text>;
}

/** Readable key-value and nested-section view for cluster API responses; strips secret values before rendering. */
export function StructuredDataView({ data }: { data: unknown }) {
  return <StructuredValue fieldKey="" value={stripSecretValues(data)} depth={0} />;
}

interface Base { api: ClusterManagementHttpAdapter; opened: boolean; onClose: () => void; onDone: () => void }
type Spaces = { namespaces: readonly string[]; defaultNamespace: string | null };
const num = (v: number | string) => (typeof v === "number" ? v : v.trim() === "" ? undefined : Number(v));
const nonEmpty = <O extends object>(o: O) => Object.fromEntries(Object.entries(o).filter(([, v]) => v !== undefined && v !== "" && !(v && typeof v === "object" && !Object.keys(v).length)));
const NamespacePick = ({ namespaces, value, onChange }: { namespaces: readonly string[]; value: string | null; onChange: (v: string | null) => void }) => (
  <AppSelect label={<LabelWithHint label={T.fieldNamespace} hint={DESCRIPTIONS.fieldClaimNamespace} />} required searchable data={[...namespaces]} value={value} onChange={onChange} nothingFoundMessage={TEXT.noNamespaces} />
);

/** Plain save flow for PATCH style edits: one submit, the problem shown inline, the same key reused only when a failed submit is retried. */
export function SaveDialog({ opened, title, hint, size = "lg", complete, submit, onClose, onDone, submitLabel, children }: {
  opened: boolean; title: string; hint: string; size?: MantineSize; complete: boolean; submitLabel?: string; submit: (key: string) => Promise<ClusterResult<unknown>>; onClose: () => void; onDone: () => void; children: React.ReactNode;
}) {
  const [problem, setProblem] = useState<NoticeLike | null>(null);
  const [busy, setBusy] = useState(false);
  const [tried, setTried] = useState(false);
  const key = useRef<string | null>(null);
  useEffect(() => { if (opened) { setTried(false); setProblem(null); key.current = null; } }, [opened]);
  const run = async () => {
    setBusy(true);
    key.current ??= newIdempotencyKey();
    const res = await submit(key.current);
    setBusy(false);
    if (!res.ok) { setProblem(noticeOf(res)); return; }
    key.current = null; onDone(); onClose();
  };
  return (
    <FormPage opened={opened} onClose={onClose} centered size={size} title={<LabelWithHint label={title} hint={hint} />} trapFocus closeOnEscape returnFocus>
      <form onSubmit={(e) => { e.preventDefault(); setTried(true); if (complete) void run(); }}>
        <Stack gap={UI_SPACE.lg}>
          {children}
          {tried && !complete && <Text size="sm" c="var(--color-danger)" role="alert">{T.incomplete}</Text>}
          {problem && <NoticeAlert notice={problem} />}
          <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
            <AppButton intent="secondary" onClick={onClose}>{T.cancel}</AppButton>
            <AppButton type="submit" loading={busy}>{submitLabel ?? T.save}</AppButton>
          </Group>
        </Stack>
      </form>
    </FormPage>
  );
}

export const MapField = ({ label, value, onChange, error }: { label: string; value: string; onChange: (v: string) => void; error?: boolean }) => (
  <AppTextarea label={label} minRows={2} autosize value={value} onChange={(e) => onChange(e.currentTarget.value)} error={error ? T.invalidLines : undefined} />
);

/** `etag` is the ETag header of the last read of the cluster; the contract requires it as If-Match. */
export function EditClusterDialog({ api, opened, onClose, onDone, current, etag }: Base & { current: ClusterWire | null; etag?: string }) {
  const [displayName, setDisplayName] = useState("");
  const [description, setDescription] = useState("");
  const [environment, setEnvironment] = useState("");
  const [ifMatch, setIfMatch] = useState("");
  const [labels, setLabels] = useState("");
  const [annotations, setAnnotations] = useState("");
  useEffect(() => {
    if (!opened || !current) return;
    setDisplayName(current.displayName); setDescription(current.description); setEnvironment(current.environment);
    setIfMatch(etag ?? ""); setLabels(""); setAnnotations("");
    // No ETag captured yet: take one from a fresh read so Save is never stuck disabled.
    if (!etag) void api.detail().then((res) => { if (res.ok && res.etag) setIfMatch(res.etag); });
  }, [opened, current, etag, api]);
  const parsed = parseKeyValueLines(labels);
  const notes = parseKeyValueLines(annotations);
  return (
    <SaveDialog opened={opened} title={T.editCluster} hint={DESCRIPTIONS.clusterDetail} complete={parsed !== null && notes !== null && ifMatch.trim() !== ""} onClose={onClose} onDone={onDone}
      submit={(key) => api.updateMetadata(nonEmpty({ displayName: displayName.trim(), description: description.trim(), environment: environment.trim(), labels: parsed ?? undefined, annotations: notes ?? undefined }), key, ifMatch.trim())}>
      <FormSection title="Identity" first>
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <AppTextInput label={T.fieldDisplayName} data-autofocus value={displayName} onChange={(e) => setDisplayName(e.currentTarget.value)} />
          <AppTextInput label={T.fieldEnvironment} value={environment} onChange={(e) => setEnvironment(e.currentTarget.value)} />
        </SimpleGrid>
        <AppTextInput label={T.fieldDescription} value={description} onChange={(e) => setDescription(e.currentTarget.value)} />
      </FormSection>
      <FormSection title="Concurrency">
        <AppTextInput label={T.fieldVersion} required value={ifMatch} onChange={(e) => setIfMatch(e.currentTarget.value)} />
      </FormSection>
      <FormSection title="Metadata">
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <MapField label={T.fieldLabels} value={labels} onChange={setLabels} error={parsed === null} />
          <MapField label={T.fieldAnnotations} value={annotations} onChange={setAnnotations} error={notes === null} />
        </SimpleGrid>
      </FormSection>
    </SaveDialog>
  );
}

export function CreateNamespaceDialog({ api, opened, onClose, onDone }: Base) {
  const [name, setName] = useState("");
  const [labels, setLabels] = useState("");
  const [annotations, setAnnotations] = useState("");
  const [quotaPreset, setQuotaPreset] = useState("");
  const parsed = parseKeyValueLines(labels);
  const notes = parseKeyValueLines(annotations);
  const values = nonEmpty({ name: name.trim(), quotaPreset: quotaPreset.trim(), labels: parsed ?? undefined, annotations: notes ?? undefined }) as { name: string; quotaPreset?: string; labels?: Record<string, string>; annotations?: Record<string, string> };
  return (
    <DryRunDialog opened={opened} size="lg" title={T.createNamespace} hint={DESCRIPTIONS.createNamespace} values={values} complete={values.name !== "" && parsed !== null && notes !== null}
      check={async (v, key) => toCreateResult(await api.checkNamespace(v, key), "Namespace", true)} create={async (v, key) => toCreateResult(await api.createNamespace(v, key), "Namespace", false)}
      onClose={onClose} onCreated={() => { onDone(); setName(""); setLabels(""); setAnnotations(""); setQuotaPreset(""); }}>
      <FormSection title="Identity" first>
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <AppTextInput label={<LabelWithHint label={T.fieldName} hint={DESCRIPTIONS.fieldNamespaceName} />} required {...FIELD_RULES.dnsLabel} data-autofocus value={name} onChange={(e) => setName(e.currentTarget.value)} />
          <AppTextInput label={T.fieldQuotaPreset} value={quotaPreset} onChange={(e) => setQuotaPreset(e.currentTarget.value)} />
        </SimpleGrid>
      </FormSection>
      <FormSection title="Metadata">
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <MapField label={T.fieldLabels} value={labels} onChange={setLabels} error={parsed === null} />
          <MapField label={T.fieldAnnotations} value={annotations} onChange={setAnnotations} error={notes === null} />
        </SimpleGrid>
      </FormSection>
    </DryRunDialog>
  );
}

export function EditNamespaceDialog({ opened, onClose, onDone, title, submit }: Omit<Base, "api"> & { title: string; submit: (body: UpdateNamespaceRequest, key: string) => Promise<ClusterResult<unknown>> }) {
  const [labels, setLabels] = useState("");
  const [annotations, setAnnotations] = useState("");
  useEffect(() => { if (opened) { setLabels(""); setAnnotations(""); } }, [opened]);
  const parsed = parseKeyValueLines(labels);
  const notes = parseKeyValueLines(annotations);
  const body = nonEmpty({ labels: parsed ?? undefined, annotations: notes ?? undefined }) as UpdateNamespaceRequest;
  return (
    <SaveDialog opened={opened} title={title} hint={DESCRIPTIONS.namespaces} complete={parsed !== null && notes !== null && Object.keys(body).length > 0} onClose={onClose} onDone={onDone} submit={(key) => submit(body, key)}>
      <MapField label={T.fieldLabels} value={labels} onChange={setLabels} error={parsed === null} />
      <MapField label={T.fieldAnnotations} value={annotations} onChange={setAnnotations} error={notes === null} />
    </SaveDialog>
  );
}

function ResourceFields(p: { cpuRequest: string; setCpuRequest: (v: string) => void; cpuLimit: string; setCpuLimit: (v: string) => void; memoryRequest: string; setMemoryRequest: (v: string) => void; memoryLimit: string; setMemoryLimit: (v: string) => void }) {
  return (
    <>
      <AppTextInput label={<LabelWithHint label={T.fieldCpuRequest} hint={DESCRIPTIONS.resources} />} value={p.cpuRequest} onChange={(e) => p.setCpuRequest(e.currentTarget.value)} />
      <AppTextInput label={T.fieldCpuLimit} value={p.cpuLimit} onChange={(e) => p.setCpuLimit(e.currentTarget.value)} />
      <AppTextInput label={T.fieldMemoryRequest} value={p.memoryRequest} onChange={(e) => p.setMemoryRequest(e.currentTarget.value)} />
      <AppTextInput label={T.fieldMemoryLimit} value={p.memoryLimit} onChange={(e) => p.setMemoryLimit(e.currentTarget.value)} />
    </>
  );
}

export function CreateWorkloadDialog({ api, opened, onClose, onDone, namespaces, defaultNamespace }: Base & Spaces) {
  const [kind, setKind] = useState<string | null>(WORKLOAD_MANAGED_KINDS[0]);
  const [containerName, setContainerName] = useState("");
  const [command, setCommand] = useState("");
  const [args, setArgs] = useState("");
  const [namespace, setNamespace] = useState<string | null>(defaultNamespace);
  const [name, setName] = useState("");
  const [image, setImage] = useState("");
  const [replicas, setReplicas] = useState<number | string>(WORKLOAD_DEFAULT_REPLICAS);
  const [port, setPort] = useState<number | string>("");
  const [schedule, setSchedule] = useState("");
  const [cpuRequest, setCpuRequest] = useState("");
  const [cpuLimit, setCpuLimit] = useState("");
  const [memoryRequest, setMemoryRequest] = useState("");
  const [memoryLimit, setMemoryLimit] = useState("");
  const [annotations, setAnnotations] = useState("");
  const [envText, setEnvText] = useState("");
  const env = parseEnvLines(envText);
  const notes = parseKeyValueLines(annotations);
  const values = {
    kind: kind ?? "", namespace: namespace ?? "", name: name.trim(), image: image.trim(), replicas: num(replicas), port: num(port), schedule: kind === "CronJob" ? schedule.trim() : "",
    cpuRequest: cpuRequest.trim(), cpuLimit: cpuLimit.trim(), memoryRequest: memoryRequest.trim(), memoryLimit: memoryLimit.trim(), annotations: notes ?? undefined,
    containerName: containerName.trim(), command: parseWords(command) ?? undefined, args: parseWords(args) ?? undefined, env: env && env.length ? env : undefined
  };
  const body = nonEmpty(values) as { kind?: WorkloadManagedKind; env?: EnvVarRef[]; containerName?: string; command?: string[]; args?: string[]; namespace: string; name: string; image: string; replicas?: number; port?: number; schedule?: string; cpuRequest?: string; cpuLimit?: string; memoryRequest?: string; memoryLimit?: string; annotations?: Record<string, string> };
  return (
    <DryRunDialog opened={opened} size="lg" title={T.createWorkload} hint={DESCRIPTIONS.workloads} values={body} complete={Boolean(values.namespace && values.name && values.image) && notes !== null && env !== null}
      check={async (v, key) => toCreateResult(await api.checkWorkload(v, key), v.kind ?? "Workload", true)} create={async (v, key) => toCreateResult(await api.createWorkload(v, key), v.kind ?? "Workload", false)}
      onClose={onClose} onCreated={onDone}>
      <FormSection title="Target & Image" first>
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <AppSelect label={<LabelWithHint label={T.fieldKind} hint={DESCRIPTIONS.workloadKind} />} data={[...WORKLOAD_MANAGED_KINDS]} value={kind} onChange={setKind} />
          <NamespacePick namespaces={namespaces} value={namespace} onChange={setNamespace} />
          <AppTextInput label={T.fieldName} required value={name} onChange={(e) => setName(e.currentTarget.value)} />
          <AppTextInput label={T.fieldImage} required value={image} onChange={(e) => setImage(e.currentTarget.value)} />
          <AppNumberInput label={T.fieldReplicas} min={0} max={REPLICAS_MAX} value={replicas} onChange={setReplicas} />
          <AppNumberInput label={T.fieldPort} min={1} value={port} onChange={setPort} />
        </SimpleGrid>
      </FormSection>
      <FormSection title="Runtime & Resources">
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <AppTextInput label={T.fieldContainerName} value={containerName} onChange={(e) => setContainerName(e.currentTarget.value)} />
          <AppTextInput label={T.fieldCommand} value={command} onChange={(e) => setCommand(e.currentTarget.value)} />
          <AppTextInput label={T.fieldArgs} value={args} onChange={(e) => setArgs(e.currentTarget.value)} />
          {kind === "CronJob" && <AppTextInput label={T.fieldSchedule} value={schedule} onChange={(e) => setSchedule(e.currentTarget.value)} />}
          <ResourceFields cpuRequest={cpuRequest} setCpuRequest={setCpuRequest} cpuLimit={cpuLimit} setCpuLimit={setCpuLimit} memoryRequest={memoryRequest} setMemoryRequest={setMemoryRequest} memoryLimit={memoryLimit} setMemoryLimit={setMemoryLimit} />
        </SimpleGrid>
      </FormSection>
      <FormSection title="Configuration">
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <AppTextarea label={T.fieldEnv} minRows={2} autosize value={envText} onChange={(e) => setEnvText(e.currentTarget.value)} error={env === null ? T.invalidEnv : undefined} />
          <MapField label={T.fieldAnnotations} value={annotations} onChange={setAnnotations} error={notes === null} />
        </SimpleGrid>
      </FormSection>
    </DryRunDialog>
  );
}

export function EditWorkloadDialog({ opened, onClose, onDone, submit, current }: Omit<Base, "api"> & { current?: WorkloadWire | null; submit: (body: UpdateClusterWorkloadRequest, key: string) => Promise<ClusterResult<unknown>> }) {
  const [image, setImage] = useState("");
  const [replicas, setReplicas] = useState<number | string>("");
  const [cpuRequest, setCpuRequest] = useState("");
  const [cpuLimit, setCpuLimit] = useState("");
  const [memoryRequest, setMemoryRequest] = useState("");
  const [memoryLimit, setMemoryLimit] = useState("");
  const [paused, setPaused] = useState<boolean | null>(null);
  const [suspend, setSuspend] = useState<boolean | null>(null);
  const [labels, setLabels] = useState("");
  const [annotations, setAnnotations] = useState("");
  const knownImage = current?.images.length === 1 ? current.images[0]! : "";
  const knownReplicas = current && current.kind !== "CronJob" ? current.desired : "";
  useEffect(() => {
    if (!opened) return;
    setImage(knownImage); setReplicas(knownReplicas); setCpuRequest(""); setCpuLimit(""); setMemoryRequest(""); setMemoryLimit(""); setPaused(null); setSuspend(null); setLabels(""); setAnnotations("");
  }, [opened, knownImage, knownReplicas]);
  const lab = parseKeyValueLines(labels);
  const notes = parseKeyValueLines(annotations);
  const body = nonEmpty({
    image: image.trim() === knownImage ? "" : image.trim(), replicas: replicas === knownReplicas ? undefined : num(replicas), cpuRequest: cpuRequest.trim(), cpuLimit: cpuLimit.trim(), memoryRequest: memoryRequest.trim(), memoryLimit: memoryLimit.trim(),
    paused: paused ?? undefined, suspend: suspend ?? undefined, labels: lab ?? undefined, annotations: notes ?? undefined
  }) as UpdateClusterWorkloadRequest;
  return (
    <SaveDialog opened={opened} size="lg" title={T.editWorkload} hint={DESCRIPTIONS.workloads} complete={lab !== null && notes !== null && Object.keys(body).length > 0} onClose={onClose} onDone={onDone} submit={(key) => submit(body, key)}>
      <FormSection title="Image & Scaling" first>
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <AppTextInput label={T.fieldImage} data-autofocus value={image} onChange={(e) => setImage(e.currentTarget.value)} />
          <AppNumberInput label={T.fieldReplicas} min={0} max={REPLICAS_MAX} value={replicas} onChange={setReplicas} />
        </SimpleGrid>
      </FormSection>
      <FormSection title="Resources">
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <ResourceFields cpuRequest={cpuRequest} setCpuRequest={setCpuRequest} cpuLimit={cpuLimit} setCpuLimit={setCpuLimit} memoryRequest={memoryRequest} setMemoryRequest={setMemoryRequest} memoryLimit={memoryLimit} setMemoryLimit={setMemoryLimit} />
        </SimpleGrid>
      </FormSection>
      <FormSection title="Controls">
        <Group gap={UI_SPACE.lg} wrap="wrap">
          <AppSwitch label={T.fieldPaused} checked={paused === true} onChange={(e) => setPaused(e.currentTarget.checked)} />
          <AppSwitch label={T.fieldSuspend} checked={suspend === true} onChange={(e) => setSuspend(e.currentTarget.checked)} />
        </Group>
      </FormSection>
      <FormSection title="Metadata">
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <MapField label={T.fieldLabels} value={labels} onChange={setLabels} error={lab === null} />
          <MapField label={T.fieldAnnotations} value={annotations} onChange={setAnnotations} error={notes === null} />
        </SimpleGrid>
      </FormSection>
    </SaveDialog>
  );
}

export function ScaleDialog({ opened, onClose, onDone, submit, current }: Omit<Base, "api"> & { current?: number; submit: (replicas: number, key: string) => Promise<ClusterResult<unknown>> }) {
  const [replicas, setReplicas] = useState<number | string>(WORKLOAD_DEFAULT_REPLICAS);
  useEffect(() => { if (opened) setReplicas(current ?? WORKLOAD_DEFAULT_REPLICAS); }, [opened, current]);
  const n = num(replicas);
  return (
    <SaveDialog opened={opened} title={T.scale} hint={DESCRIPTIONS.desiredReady} complete={n !== undefined && Number.isInteger(n) && n >= 0 && n <= REPLICAS_MAX} onClose={onClose} onDone={onDone} submit={(key) => submit(n ?? 0, key)}>
      <AppNumberInput label={T.fieldReplicas} required data-autofocus min={0} max={REPLICAS_MAX} allowDecimal={false} value={replicas} onChange={setReplicas} />
    </SaveDialog>
  );
}

function ServiceFields(p: { type: string | null; setType: (v: string | null) => void; selector: string; setSelector: (v: string) => void; ports: string; setPorts: (v: string) => void; labels: string; setLabels: (v: string) => void; selectorOk: boolean; portsOk: boolean; labelsOk: boolean }) {
  return (
    <>
      <AppSelect label={<LabelWithHint label={T.fieldServiceType} hint={DESCRIPTIONS.serviceType} />} data={[...SERVICE_TYPES]} value={p.type} onChange={p.setType} />
      <MapField label={T.fieldSelector} value={p.selector} onChange={p.setSelector} error={!p.selectorOk} />
      <AppTextarea label={T.fieldPorts} minRows={2} autosize value={p.ports} onChange={(e) => p.setPorts(e.currentTarget.value)} error={p.portsOk ? undefined : T.invalidPorts} />
      <MapField label={T.fieldLabels} value={p.labels} onChange={p.setLabels} error={!p.labelsOk} />
    </>
  );
}

export function CreateServiceDialog({ api, opened, onClose, onDone, namespaces, defaultNamespace }: Base & Spaces) {
  const [namespace, setNamespace] = useState<string | null>(defaultNamespace);
  const [name, setName] = useState("");
  const [type, setType] = useState<string | null>(SERVICE_TYPES[0]);
  const [selector, setSelector] = useState("");
  const [ports, setPorts] = useState("");
  const [labels, setLabels] = useState("");
  const sel = parseKeyValueLines(selector);
  const prt = parsePortLines(ports);
  const lab = parseKeyValueLines(labels);
  const body = { namespace: namespace ?? "", name: name.trim(), type: (type ?? undefined) as ServiceType | undefined, ...(sel && Object.keys(sel).length ? { selector: sel } : {}), ports: prt ?? [], ...(lab && Object.keys(lab).length ? { labels: lab } : {}) };
  return (
    <DryRunDialog opened={opened} size="lg" title={T.createService} hint={DESCRIPTIONS.services} values={body} complete={Boolean(body.namespace && body.name && sel && prt && prt.length && lab)}
      check={async (v, key) => toCreateResult(await api.checkService(v, key), "Service", true)} create={async (v, key) => toCreateResult(await api.createService(v, key), "Service", false)} onClose={onClose} onCreated={onDone}>
      <FormSection title="Identity" first>
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <NamespacePick namespaces={namespaces} value={namespace} onChange={setNamespace} />
          <AppTextInput label={T.fieldName} required {...FIELD_RULES.dnsLabel} value={name} onChange={(e) => setName(e.currentTarget.value)} />
        </SimpleGrid>
      </FormSection>
      <FormSection title="Routing & Labels">
        <ServiceFields type={type} setType={setType} selector={selector} setSelector={setSelector} ports={ports} setPorts={setPorts} labels={labels} setLabels={setLabels} selectorOk={sel !== null} portsOk={prt !== null} labelsOk={lab !== null} />
      </FormSection>
    </DryRunDialog>
  );
}

export function EditServiceDialog({ opened, onClose, onDone, submit }: Omit<Base, "api"> & { submit: (body: UpdateServiceRequest, key: string) => Promise<ClusterResult<unknown>> }) {
  const [type, setType] = useState<string | null>(null);
  const [selector, setSelector] = useState("");
  const [ports, setPorts] = useState("");
  const [labels, setLabels] = useState("");
  useEffect(() => { if (opened) { setType(null); setSelector(""); setPorts(""); setLabels(""); } }, [opened]);
  const sel = parseKeyValueLines(selector);
  const prt = parsePortLines(ports);
  const lab = parseKeyValueLines(labels);
  const body = nonEmpty({ type: (type ?? undefined) as ServiceType | undefined, selector: sel ?? undefined, ports: prt && prt.length ? prt : undefined, labels: lab ?? undefined }) as UpdateServiceRequest;
  return (
    <SaveDialog opened={opened} title={T.editService} hint={DESCRIPTIONS.services} complete={sel !== null && prt !== null && lab !== null && Object.keys(body).length > 0} onClose={onClose} onDone={onDone} submit={(key) => submit(body, key)}>
      <ServiceFields type={type} setType={setType} selector={selector} setSelector={setSelector} ports={ports} setPorts={setPorts} labels={labels} setLabels={setLabels} selectorOk={sel !== null} portsOk={prt !== null} labelsOk={lab !== null} />
    </SaveDialog>
  );
}

export function CreateClaimDialog({ api, opened, onClose, onDone, namespaces, defaultNamespace }: Base & Spaces) {
  const [classes, setClasses] = useState<string[] | null>(null);
  const [classProblem, setClassProblem] = useState<NoticeLike | null>(null);
  const [namespace, setNamespace] = useState<string | null>(defaultNamespace);
  const [name, setName] = useState("");
  const [storageClass, setStorageClass] = useState<string | null>(null);
  const [accessMode, setAccessMode] = useState<string | null>(null);
  const [size, setSize] = useState("");
  useEffect(() => {
    if (!opened) return;
    void api.storageClasses().then((res) => { if (res.ok) { setClasses(itemsOf<StorageClassWire>(res.data).map((c) => c.name)); setClassProblem(null); } else setClassProblem(noticeOf(res)); });
  }, [api, opened]);
  const values = { namespace: namespace ?? "", name: name.trim(), size: size.trim(), storageClass: storageClass ?? "", accessMode: accessMode ?? "" };
  return (
    <DryRunDialog opened={opened} size="lg" title={T.createClaim} hint={DESCRIPTIONS.createClaim} values={values} complete={Object.values(values).every((v) => v !== "")}
      check={async (v, key) => toCreateResult(await api.checkClaim(v, key), "PersistentVolumeClaim", true)} create={async (v, key) => toCreateResult(await api.createClaim(v, key), "PersistentVolumeClaim", false)} onClose={onClose} onCreated={onDone}>
      <FormSection title="Target" first>
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <NamespacePick namespaces={namespaces} value={namespace} onChange={setNamespace} />
          <AppTextInput label={<LabelWithHint label={T.fieldName} hint={DESCRIPTIONS.fieldClaimName} />} required {...FIELD_RULES.dnsLabel} value={name} onChange={(e) => setName(e.currentTarget.value)} />
        </SimpleGrid>
      </FormSection>
      <FormSection title="Storage Specification">
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <AppSelect label={<LabelWithHint label={T.fieldStorageClass} hint={DESCRIPTIONS.fieldStorageClass} />} required data={classes ?? []} value={storageClass} onChange={setStorageClass} nothingFoundMessage={TEXT.noStorageClasses} />
          <AppSelect label={<LabelWithHint label={T.fieldAccessMode} hint={DESCRIPTIONS.fieldAccessMode} />} required data={[...ACCESS_MODES]} value={accessMode} onChange={setAccessMode} />
          <AppTextInput label={<LabelWithHint label={T.fieldSize} hint={DESCRIPTIONS.fieldSize} />} required {...FIELD_RULES.memory} value={size} onChange={(e) => setSize(e.currentTarget.value)} />
        </SimpleGrid>
      </FormSection>
      {classProblem && <NoticeAlert notice={classProblem} />}
      {classes && classes.length === 0 && <Alert color={THEME_STATUS_COLOR.pending} role="status">{TEXT.noStorageClasses}</Alert>}
    </DryRunDialog>
  );
}

export function CreateConfigMapDialog({ api, opened, onClose, onDone, namespaces, defaultNamespace }: Base & Spaces) {
  const [namespace, setNamespace] = useState<string | null>(defaultNamespace);
  const [name, setName] = useState("");
  const [data, setData] = useState("");
  const [labels, setLabels] = useState("");
  const parsed = parseKeyValueLines(data);
  const lab = parseKeyValueLines(labels);
  const values = { namespace: namespace ?? "", name: name.trim(), ...(parsed && Object.keys(parsed).length ? { data: parsed } : {}), ...(lab && Object.keys(lab).length ? { labels: lab } : {}) };
  return (
    <DryRunDialog opened={opened} title={T.createConfigMap} hint={DESCRIPTIONS.configMaps} values={values} complete={Boolean(values.namespace && values.name && parsed && lab)}
      check={async (v, key) => toCreateResult(await api.checkConfigMap(v, key), "ConfigMap", true)} create={async (v, key) => toCreateResult(await api.createConfigMap(v, key), "ConfigMap", false)} onClose={onClose} onCreated={onDone}>
      <NamespacePick namespaces={namespaces} value={namespace} onChange={setNamespace} />
      <AppTextInput label={T.fieldName} required value={name} onChange={(e) => setName(e.currentTarget.value)} />
      <MapField label={T.fieldData} value={data} onChange={setData} error={parsed === null} />
      <MapField label={T.fieldLabels} value={labels} onChange={setLabels} error={lab === null} />
    </DryRunDialog>
  );
}

export function EditConfigMapDialog({ opened, onClose, onDone, submit }: Omit<Base, "api"> & { submit: (body: UpdateConfigMapRequest, key: string) => Promise<ClusterResult<unknown>> }) {
  const [data, setData] = useState("");
  const [labels, setLabels] = useState("");
  useEffect(() => { if (opened) { setData(""); setLabels(""); } }, [opened]);
  const parsed = parseKeyValueLines(data);
  const lab = parseKeyValueLines(labels);
  const body = nonEmpty({ data: parsed ?? undefined, labels: lab ?? undefined }) as UpdateConfigMapRequest;
  return (
    <SaveDialog opened={opened} title={T.editConfigMap} hint={DESCRIPTIONS.configMaps} complete={parsed !== null && lab !== null && Object.keys(body).length > 0} onClose={onClose} onDone={onDone} submit={(key) => submit(body, key)}>
      <MapField label={T.fieldData} value={data} onChange={setData} error={parsed === null} />
      <MapField label={T.fieldLabels} value={labels} onChange={setLabels} error={lab === null} />
    </SaveDialog>
  );
}

/** Values go in as stringData and are never read back; the field is cleared as soon as the dialog closes. */
export function SecretDialog({ api, opened, onClose, onDone, namespaces, defaultNamespace }: Base & Spaces) {
  const [namespace, setNamespace] = useState<string | null>(defaultNamespace);
  const [name, setName] = useState("");
  const [type, setType] = useState(SECRET_TYPE_DEFAULT);
  const [values, setValues] = useState("");
  const [upsert, setUpsert] = useState(false);
  useEffect(() => { if (!opened) setValues(""); }, [opened]);
  const parsed = parseKeyValueLines(values);
  const body = { namespace: namespace ?? "", name: name.trim(), type: type.trim(), stringData: parsed ?? {}, ...(upsert ? { upsert: true } : {}) };
  return (
    <DryRunDialog opened={opened} size="lg" title={T.createSecret} hint={DESCRIPTIONS.secrets} values={body} complete={Boolean(body.namespace && body.name && parsed && Object.keys(parsed).length)}
      check={async (v, key) => toCreateResult(await api.checkSecret(v, key), "Secret", true)} create={async (v, key) => toCreateResult(await api.saveSecret(v, key), "Secret", false)} onClose={onClose} onCreated={() => { setValues(""); onDone(); }}>
      <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>{T.secretNote}</Alert>
      <FormSection title="Identity" first>
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <NamespacePick namespaces={namespaces} value={namespace} onChange={setNamespace} />
          <AppTextInput label={T.fieldName} required value={name} onChange={(e) => setName(e.currentTarget.value)} />
        </SimpleGrid>
        <AppTextInput label={T.fieldSecretType} value={type} onChange={(e) => setType(e.currentTarget.value)} />
      </FormSection>
      <FormSection title="Secret Data">
        <AppTextarea label={T.fieldSecretValues} minRows={2} autosize autoComplete="off" value={values} onChange={(e) => setValues(e.currentTarget.value)} error={parsed === null ? T.invalidLines : undefined} />
        <AppSwitch label={T.fieldUpsert} checked={upsert} onChange={(e) => setUpsert(e.currentTarget.checked)} />
      </FormSection>
    </DryRunDialog>
  );
}

export interface ViewerSpec { title: string; hint: string; load: () => Promise<ClusterResult<unknown>> }

/** Read-only viewer for any single GET: loads when opened, shows the shimmer, the problem or the data. Secret value fields are stripped before render. */
export function ViewerDialog({ view, onClose }: { view: ViewerSpec | null; onClose: () => void }) {
  const [data, setData] = useState<unknown>(null);
  const [problem, setProblem] = useState<NoticeLike | null>(null);
  useEffect(() => {
    setData(null); setProblem(null);
    if (!view) return;
    let live = true;
    void view.load().then((res) => { if (!live) return; if (res.ok) setData(res.data); else setProblem(noticeOf(res)); });
    return () => { live = false; };
  }, [view]);
  return (
    <Modal opened={view !== null} onClose={onClose} centered size="lg" title={view ? <LabelWithHint label={view.title} hint={view.hint} /> : ""} trapFocus closeOnEscape returnFocus>
      <Stack gap={UI_SPACE.lg}>
        {!data && !problem && <TableSkeleton rows={3} columns={2} />}
        {problem && <NoticeAlert notice={problem} />}
        {data !== null && <StructuredDataView data={data} />}
        <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
          <AppButton intent="secondary" onClick={onClose}>{T.close}</AppButton>
        </Group>
      </Stack>
    </Modal>
  );
}

/** Pod logs with the contract's query: container, tailLines and sinceSeconds as numbers, timestamps and previous as booleans. */
export function LogsDialog({ api, pod, onClose }: { api: ClusterManagementHttpAdapter; pod: PodRef | null; onClose: () => void }) {
  const [containers, setContainers] = useState<string[]>([]);
  const [container, setContainer] = useState<string | null>(null);
  const [tail, setTail] = useState<number | string>(LOG_TAIL_DEFAULT);
  const [since, setSince] = useState<number | string>("");
  const [timestamps, setTimestamps] = useState(false);
  const [previous, setPrevious] = useState(false);
  const [logs, setLogs] = useState<PodLogsWire | null>(null);
  const [problem, setProblem] = useState<NoticeLike | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    setLogs(null); setProblem(null); setContainer(null); setContainers([]);
    if (pod) void api.podContainers(pod).then((res) => { if (res.ok) setContainers(itemsOf<ContainerWire>(res.data).map((c) => c.name)); else setProblem(noticeOf(res)); });
  }, [api, pod]);
  const load = async () => {
    if (!pod) return;
    setBusy(true);
    const res = await api.podLogs(pod, { container: container ?? undefined, tailLines: num(tail), sinceSeconds: num(since), timestamps, previous });
    setBusy(false);
    if (!res.ok) { setProblem(noticeOf(res)); return; }
    setProblem(null);
    setLogs(res.data);
  };
  return (
    <Modal opened={pod !== null} onClose={onClose} centered size="xl" title={<LabelWithHint label={`${T.logs}: ${pod?.podName ?? ""}`} hint={DESCRIPTIONS.logs} />} trapFocus closeOnEscape returnFocus>
      <Stack gap={UI_SPACE.lg}>
        <FormSection title="Query" first>
          <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
            <AppSelect label={T.fieldContainer} clearable data={containers} value={container} onChange={setContainer} />
            <AppNumberInput label={T.fieldTailLines} min={1} max={LOG_TAIL_MAX} allowDecimal={false} value={tail} onChange={setTail} />
            <AppNumberInput label={T.fieldSinceSeconds} min={1} allowDecimal={false} value={since} onChange={setSince} />
          </SimpleGrid>
          <Group justify="space-between" align="center" wrap="wrap" gap={UI_SPACE.lg} pt={UI_SPACE.sm}>
            <Group gap={UI_SPACE.lg} wrap="wrap">
              <AppSwitch label={T.fieldTimestamps} checked={timestamps} onChange={(e) => setTimestamps(e.currentTarget.checked)} />
              <AppSwitch label={T.fieldPrevious} checked={previous} onChange={(e) => setPrevious(e.currentTarget.checked)} />
            </Group>
            <AppButton compact loading={busy} onClick={() => void load()}>{T.loadLogs}</AppButton>
          </Group>
        </FormSection>
        {problem && <NoticeAlert notice={problem} />}
        {busy && logs === null && <TableSkeleton rows={3} columns={1} />}
        {logs?.truncated && <Alert color={THEME_STATUS_COLOR.pending} role="status">{T.logsTruncated}</Alert>}
        {logs !== null && (logs.lines.length ? (
          <Stack gap={0} style={{ background: "var(--bg-terminal)", borderRadius: "var(--mantine-radius-md)", border: "1px solid var(--border-subtle)", overflow: "hidden" }}>
            <Group justify="space-between" align="center" px={UI_SPACE.lg} py={UI_SPACE.sm} wrap="nowrap" style={{ borderBottom: "1px solid rgba(255, 255, 255, 0.08)", background: "rgba(255, 255, 255, 0.03)" }}>
              <Group gap={UI_SPACE.sm} wrap="nowrap" miw={0}>
                <Text size="xs" fw={500} ff="monospace" c="var(--fg-terminal)" style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                  {pod?.podName ?? "pod"}{container ? ` / ${container}` : ""}
                </Text>
              </Group>
              <Text size="xs" ff="monospace" c="var(--fg-terminal-muted)" className="tabular-nums" style={{ flexShrink: 0 }}>
                {logs.lines.length} lines
              </Text>
            </Group>
            <ScrollArea.Autosize mah={360} type="auto">
              <Code block className="tabular-nums" style={{ background: "var(--bg-terminal)", color: "var(--fg-terminal)", padding: UI_SPACE.lg, fontSize: 12, lineHeight: 1.6, margin: 0 }}>{logs.lines.join("\n")}</Code>
            </ScrollArea.Autosize>
          </Stack>
        ) : <Text size="sm" c="dimmed">{T.noLogs}</Text>)}
        <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
          <AppButton intent="secondary" onClick={onClose}>{T.close}</AppButton>
        </Group>
      </Stack>
    </Modal>
  );
}

/** POST /api/v1/clusters through the existing self-service adapter; the spec defaults come from its `buildGkeClusterSpec`. */
export function RegisterClusterDialog({ ssp, token, opened, onClose, onDone }: { ssp: SelfServiceProvisioningHttpAdapter; token: string; opened: boolean; onClose: () => void; onDone: () => void }) {
  const [clusterId, setClusterId] = useState("");
  const [projectId, setProjectId] = useState("");
  const [location, setLocation] = useState(REGISTER_DEFAULT_LOCATION);
  const [releaseChannel, setReleaseChannel] = useState<string | null>("REGULAR");
  const [kmsKeyName, setKmsKeyName] = useState("");
  const [privateCluster, setPrivateCluster] = useState(true);
  const [backupAgentEnabled, setBackupAgentEnabled] = useState(true);
  const complete = [clusterId, projectId, location, kmsKeyName].every((v) => v.trim() !== "") && releaseChannel !== null;
  return (
    <SaveDialog opened={opened} title={T.registerCluster} hint={DESCRIPTIONS.registered} complete={complete} onClose={onClose} onDone={() => { setClusterId(""); onDone(); }}
      submit={async () => {
        const res = await ssp.provisionCluster(token, buildGkeClusterSpec({ clusterId, projectId, location, releaseChannel: releaseChannel as ReleaseChannel, kmsKeyName, privateCluster, backupAgentEnabled }));
        return res.success ? { ok: true as const, data: res.data } : { ok: false as const, problem: res.error.message };
      }}>
      <FormSection title="Cluster Identity" first>
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <PlainTextInput label={T.fieldClusterId} required {...FIELD_RULES.clusterId} data-autofocus value={clusterId} onChange={(e) => setClusterId(e.currentTarget.value)} />
          <AppTextInput label={T.fieldProjectId} required {...FIELD_RULES.cloudToken} value={projectId} onChange={(e) => setProjectId(e.currentTarget.value)} />
          <RegionInput cloud="gcp" label={T.fieldLocation} required value={location} onChange={(e) => setLocation(e.currentTarget.value)} />
          <AppSelect label={T.fieldReleaseChannel} required data={[...RELEASE_CHANNELS]} value={releaseChannel} onChange={setReleaseChannel} />
        </SimpleGrid>
      </FormSection>
      <FormSection title="Security & Protection">
        <AppTextInput label={T.fieldKmsKey} required {...FIELD_RULES.kmsKeyName} value={kmsKeyName} onChange={(e) => setKmsKeyName(e.currentTarget.value)} />
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.sm}>
          <AppSwitch label={T.fieldPrivate} checked={privateCluster} onChange={(e) => setPrivateCluster(e.currentTarget.checked)} />
          <AppSwitch label={T.fieldBackup} checked={backupAgentEnabled} onChange={(e) => setBackupAgentEnabled(e.currentTarget.checked)} />
        </SimpleGrid>
      </FormSection>
    </SaveDialog>
  );
}

/** Like SaveDialog, but the answer is shown: the request, then its result body, so an operation with a report (drain, rollback, exec) is never reduced to "done". */
function ResultDialog<D>({ opened, title, hint, complete, label, submit, onClose, onDone, children }: {
  opened: boolean; title: string; hint: string; complete: boolean; label: string; submit: (key: string) => Promise<ClusterResult<D>>; onClose: () => void; onDone: () => void; children: React.ReactNode;
}) {
  const [problem, setProblem] = useState<NoticeLike | null>(null);
  const [result, setResult] = useState<D | null>(null);
  const [busy, setBusy] = useState(false);
  const [tried, setTried] = useState(false);
  useEffect(() => { if (opened) { setTried(false); setProblem(null); setResult(null); } }, [opened]);
  const run = async () => {
    setBusy(true);
    const res = await submit(newIdempotencyKey());
    setBusy(false);
    if (!res.ok) { setProblem(noticeOf(res)); setResult(null); return; }
    setProblem(null); setResult(res.data); onDone();
  };
  return (
    <FormPage opened={opened} onClose={onClose} centered size="lg" title={<LabelWithHint label={title} hint={hint} />} trapFocus closeOnEscape returnFocus>
      <form onSubmit={(e) => { e.preventDefault(); setTried(true); if (complete) void run(); }}>
        <Stack gap={UI_SPACE.lg}>
          {children}
          {tried && !complete && <Text size="sm" c="var(--color-danger)" role="alert">{T.incomplete}</Text>}
          {problem && <NoticeAlert notice={problem} />}
          {result !== null && <StructuredDataView data={result} />}
          <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
            <AppButton intent="secondary" onClick={onClose}>{T.close}</AppButton>
            <AppButton type="submit" loading={busy}>{label}</AppButton>
          </Group>
        </Stack>
      </form>
    </FormPage>
  );
}

/** POST .../drain with DrainNodeRequest: gracePeriodSeconds, ignoreDaemonSets, deleteEmptyDirData, force, dryRun. */
export function DrainDialog({ opened, onClose, onDone, submit }: Omit<Base, "api"> & { submit: (body: DrainNodeRequest, key: string) => Promise<ClusterResult<unknown>> }) {
  const [grace, setGrace] = useState<number | string>("");
  const [ignoreDaemonSets, setIgnoreDaemonSets] = useState(true);
  const [deleteEmptyDirData, setDeleteEmptyDirData] = useState(false);
  const [force, setForce] = useState(false);
  const [dryRun, setDryRun] = useState(true);
  const g = num(grace);
  const body: DrainNodeRequest = { ...(g !== undefined ? { gracePeriodSeconds: g } : {}), ignoreDaemonSets, deleteEmptyDirData, force, dryRun };
  return (
    <ResultDialog opened={opened} title={T.drain} hint={DESCRIPTIONS.schedulable} complete={g === undefined || (Number.isInteger(g) && g >= 0)} label={dryRun ? T.drainCheck : T.drain} onClose={onClose} onDone={onDone} submit={(key) => submit(body, key)}>
      <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>{T.drainConfirm}</Alert>
      <FormSection title="Eviction Timing" first>
        <AppNumberInput label={T.fieldGrace} min={0} allowDecimal={false} value={grace} onChange={setGrace} />
      </FormSection>
      <FormSection title="Safety Options">
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.sm}>
          <AppSwitch label={T.fieldIgnoreDaemonSets} checked={ignoreDaemonSets} onChange={(e) => setIgnoreDaemonSets(e.currentTarget.checked)} />
          <AppSwitch label={T.fieldDeleteEmptyDir} checked={deleteEmptyDirData} onChange={(e) => setDeleteEmptyDirData(e.currentTarget.checked)} />
          <AppSwitch label={T.fieldForce} checked={force} onChange={(e) => setForce(e.currentTarget.checked)} />
          <AppSwitch label={T.fieldDryRun} checked={dryRun} onChange={(e) => setDryRun(e.currentTarget.checked)} />
        </SimpleGrid>
      </FormSection>
    </ResultDialog>
  );
}

/** POST .../rollback with RollbackWorkloadRequest: an empty revision rolls back to the previous one. */
export function RollbackDialog({ opened, onClose, onDone, submit }: Omit<Base, "api"> & { submit: (body: RollbackWorkloadRequest, key: string) => Promise<ClusterResult<unknown>> }) {
  const [revision, setRevision] = useState<number | string>("");
  const r = num(revision);
  return (
    <ResultDialog opened={opened} title={T.rollback} hint={DESCRIPTIONS.history} complete={r === undefined || (Number.isInteger(r) && r >= 0)} label={T.rollback} onClose={onClose} onDone={onDone} submit={(key) => submit(r === undefined ? {} : { revision: r }, key)}>
      <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>{T.rollbackConfirm}</Alert>
      <AppNumberInput label={T.fieldRevision} min={0} allowDecimal={false} value={revision} onChange={setRevision} />
    </ResultDialog>
  );
}

/** POST .../exec with PodExecRequest: container, command and tty. The API fails closed with 403 unless exec is switched on, and that problem is shown as it is. */
export function ExecDialog({ api, pod, onClose }: { api: ClusterManagementHttpAdapter; pod: PodRef | null; onClose: () => void }) {
  const [containers, setContainers] = useState<string[]>([]);
  const [container, setContainer] = useState<string | null>(null);
  const [command, setCommand] = useState("");
  const [tty, setTty] = useState(false);
  useEffect(() => {
    setContainer(null); setContainers([]); setCommand(""); setTty(false);
    if (pod) void api.podContainers(pod).then((res) => { if (res.ok) setContainers(itemsOf<ContainerWire>(res.data).map((c) => c.name)); });
  }, [api, pod]);
  const words = parseWords(command);
  const body: PodExecRequest = { ...(container ? { container } : {}), ...(words ? { command: words } : {}), tty };
  return (
    <ResultDialog opened={pod !== null} title={`${T.exec}: ${pod?.podName ?? ""}`} hint={DESCRIPTIONS.pods} complete={words !== null} label={T.exec} onClose={onClose} onDone={() => undefined}
      submit={(key) => api.execPod(pod as PodRef, body, key)}>
      <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>{T.execConfirm}</Alert>
      <FormSection title="Target & Command" first>
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
          <AppSelect label={T.fieldContainer} clearable data={containers} value={container} onChange={setContainer} />
          <AppTextInput label={T.fieldExecCommand} required value={command} onChange={(e) => setCommand(e.currentTarget.value)} />
        </SimpleGrid>
      </FormSection>
      <FormSection title="Session">
        <AppSwitch label={T.fieldTty} checked={tty} onChange={(e) => setTty(e.currentTarget.checked)} />
      </FormSection>
    </ResultDialog>
  );
}
