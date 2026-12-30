"use client";

import { FormPage } from "../../../shared/ui/form-page";
import { FIELD_RULES } from "../../../shared/field-rules";
import React, { useEffect, useRef, useState } from "react";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { Alert, Group, type MantineSize, Stack, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { LabelWithHint } from "../../../shared/ui/info-hint";
import { NoticeAlert, type NoticeLike } from "../../../shared/ui/problem-alert";
import { noticeOf } from "../controller/cluster-management.helpers";
import type { ClusterOverviewHttpAdapter, ClusterResult } from "../adapter/cluster-overview.adapter";
import { ACCESS_MODES, DESCRIPTIONS, TEXT } from "../constants/cluster-overview.constants";
import type { CreateResultWire, StorageClassWire } from "../models/cluster-overview.model";

interface FrameProps<V> {
  opened: boolean; title: string; hint: string; size?: MantineSize; values: V; complete: boolean;
  check: (v: V, key: string) => Promise<ClusterResult<CreateResultWire>>; create: (v: V, key: string) => Promise<ClusterResult<CreateResultWire>>;
  onClose: () => void; onCreated: () => void; children: React.ReactNode;
}

/**
 * Shared check (dry run) then create flow. Any edit to the values clears the check and starts a new create attempt,
 * so Create always matches what was checked. The create key is reused only when the same submit is retried after a failure.
 */
export function DryRunDialog<V>({ opened, title, hint, size, values, complete, check, create, onClose, onCreated, children }: FrameProps<V>) {
  const [result, setResult] = useState<CreateResultWire | null>(null);
  const [problem, setProblem] = useState<NoticeLike | null>(null);
  const [busy, setBusy] = useState(false);
  const [tried, setTried] = useState(false);
  const createKey = useRef<string | null>(null);
  const signature = JSON.stringify(values);
  useEffect(() => { setResult(null); setProblem(null); createKey.current = null; }, [signature]);
  const run = async (apply: boolean) => {
    setBusy(true);
    if (apply) createKey.current ??= newIdempotencyKey();
    const res = await (apply ? create(values, createKey.current as string) : check(values, newIdempotencyKey()));
    setBusy(false);
    if (!res.ok) { setProblem(noticeOf(res)); return; }
    setProblem(null);
    if (apply) { createKey.current = null; onCreated(); onClose(); } else setResult(res.data);
  };
  return (
    <FormPage opened={opened} onClose={onClose} centered size={size} title={<LabelWithHint label={title} hint={hint} />} trapFocus closeOnEscape returnFocus>
      <form onSubmit={(e) => { e.preventDefault(); setTried(true); if (complete) void run(false); }}>
        <Stack gap={UI_SPACE.lg}>
          {children}
          {tried && !complete && <Text size="sm" c="var(--color-danger)" role="alert">{TEXT.incomplete}</Text>}
          {problem && <NoticeAlert notice={problem} />}
          {result && (
            <Alert color={THEME_STATUS_COLOR.ok} role="status">
              <Text size="sm" fw={600}>{TEXT.checkOk}</Text>
              <Text size="sm">{result.kind} {result.namespace ? `${result.namespace}/` : ""}{result.name} {TEXT.accepted}.</Text>
            </Alert>
          )}
          <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
            <AppButton intent="secondary" onClick={onClose}>{TEXT.cancel}</AppButton>
            <AppButton intent="secondary" type="submit" loading={busy}>{TEXT.check}</AppButton>
            <AppButton loading={busy} disabled={!complete || !result} onClick={() => void run(true)}>{TEXT.create}</AppButton>
          </Group>
        </Stack>
      </form>
    </FormPage>
  );
}

/** Quota presets need a listing endpoint, so the dialog sends the name only. */
export function CreateNamespaceDialog({ api, opened, onClose, onCreated }: { api: ClusterOverviewHttpAdapter; opened: boolean; onClose: () => void; onCreated: (name: string) => void }) {
  const [name, setName] = useState("");
  const values = { name: name.trim() };
  return (
    <DryRunDialog
      opened={opened} title={TEXT.createNamespaceTitle} hint={DESCRIPTIONS.createNamespace} values={values} complete={values.name !== ""}
      check={(v, key) => api.checkNamespace(v, key)} create={(v, key) => api.createNamespace(v, key)} onClose={onClose}
      onCreated={() => { onCreated(values.name); setName(""); }}
    >
      <AppTextInput label={<LabelWithHint label={TEXT.fieldName} hint={DESCRIPTIONS.fieldNamespaceName} />} required {...FIELD_RULES.dnsLabel} data-autofocus value={name} onChange={(e) => setName(e.currentTarget.value)} />
    </DryRunDialog>
  );
}

export function CreateClaimDialog({ api, namespaces, defaultNamespace, opened, onClose, onCreated }: {
  api: ClusterOverviewHttpAdapter; namespaces: readonly string[]; defaultNamespace: string | null; opened: boolean; onClose: () => void; onCreated: () => void;
}) {
  const [classes, setClasses] = useState<StorageClassWire[] | null>(null);
  const [classProblem, setClassProblem] = useState("");
  const [namespace, setNamespace] = useState<string | null>(defaultNamespace);
  const [name, setName] = useState("");
  const [storageClass, setStorageClass] = useState<string | null>(null);
  const [accessMode, setAccessMode] = useState<string | null>(null);
  const [size, setSize] = useState("");
  useEffect(() => {
    if (!opened) return;
    void api.storageClasses().then((res) => { if (res.ok) { setClasses(res.data.items); setClassProblem(""); } else setClassProblem(res.problem); });
  }, [api, opened]);
  const values = { namespace: namespace ?? "", name: name.trim(), size: size.trim(), storageClass: storageClass ?? "", accessMode: accessMode ?? "" };
  return (
    <DryRunDialog
      opened={opened} title={TEXT.createClaimTitle} hint={DESCRIPTIONS.createClaim} values={values} complete={Object.values(values).every((v) => v !== "")}
      check={(v, key) => api.checkClaim(v, key)} create={(v, key) => api.createClaim(v, key)} onClose={onClose} onCreated={onCreated}
    >
      <AppSelect label={<LabelWithHint label={TEXT.fieldClaimNamespace} hint={DESCRIPTIONS.fieldClaimNamespace} />} required searchable data={[...namespaces]} value={namespace} onChange={setNamespace} nothingFoundMessage={TEXT.noNamespaces} />
      <AppTextInput label={<LabelWithHint label={TEXT.fieldName} hint={DESCRIPTIONS.fieldClaimName} />} required {...FIELD_RULES.dnsLabel} value={name} onChange={(e) => setName(e.currentTarget.value)} />
      <AppSelect label={<LabelWithHint label={TEXT.fieldStorageClass} hint={DESCRIPTIONS.fieldStorageClass} />} required data={(classes ?? []).map((c) => c.name)} value={storageClass} onChange={setStorageClass} nothingFoundMessage={TEXT.noStorageClasses} />
      {classProblem && <NoticeAlert notice={{ ok: false, text: classProblem }} />}
      {classes && classes.length === 0 && <Alert color={THEME_STATUS_COLOR.pending} role="status">{TEXT.noStorageClasses}</Alert>}
      <AppSelect label={<LabelWithHint label={TEXT.fieldAccessMode} hint={DESCRIPTIONS.fieldAccessMode} />} required data={[...ACCESS_MODES]} value={accessMode} onChange={setAccessMode} />
      <AppTextInput label={<LabelWithHint label={TEXT.fieldSize} hint={DESCRIPTIONS.fieldSize} />} required value={size} onChange={(e) => setSize(e.currentTarget.value)} />
    </DryRunDialog>
  );
}
