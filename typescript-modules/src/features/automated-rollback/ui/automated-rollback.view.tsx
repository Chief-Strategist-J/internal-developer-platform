"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Alert, Anchor, Badge, Code, Group, Modal, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { useBackendList } from "../../../shared/use-backend-list";
import { ActionLifecycle, AppButton } from "../../../shared/ui/action-button";
import { CreateReasonDialog, CreateRecordDialog } from "../../../shared/ui/create-dialog";
import { FeaturePage } from "../../../shared/ui/feature-page";
import { InfoHint, LabelWithHint } from "../../../shared/ui/info-hint";
import { CREATE_OPTION_VALUE, withCreateOption } from "../../../shared/utils.create";
import { ROLLBACK_CREATE_LABELS, ROLLBACK_HINTS, ROLLBACK_REASON_DIALOG, ROLLBACK_RUN } from "../models/automated-rollback.descriptions";
import { AppSegmentedControl, AppSelect, AppSwitch, AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SettingsPanel } from "../../../shared/ui/settings-panel";
import { word } from "../../../shared/utils.plain";
import { AutomatedRollbackHttpAdapter } from "../adapter/automated-rollback.adapter";
import { EffectiveSettingsModel, RollbackEventModel, RollbackRunOption, RollbackTargetModel, TriggerRollbackModel, buildTriggerBody, canTriggerRollback } from "../models/automated-rollback.model";
import { ROLLBACK_SETTINGS } from "../models/automated-rollback.settings";
import { RollbackStatus } from "./automated-rollback.status";

const EMPTY: TriggerRollbackModel = { serviceName: "", rolloutId: "", abortedSha: "", targetSha: "", mode: "CANARY_ABORT", reason: "", newWritesReadableByOldVersion: false };

export function AutomatedRollbackViewComponent({ token, baseUrl, onSignIn, deployRuns = [] }: { token: string; baseUrl: string; onSignIn: () => void; deployRuns?: readonly RollbackRunOption[] }) {
  const api = useMemoApi(baseUrl);
  const [runId, setRunId] = useState("");
  const [manual, setManual] = useState(false);
  const [target, setTarget] = useState<RollbackTargetModel | "loading" | "failed" | null>(null);
  const [tab, setTab] = useState("console");
  const [events, setEvents] = useState<readonly RollbackEventModel[]>([]);
  const [effective, setEffective] = useState<EffectiveSettingsModel | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [form, setForm] = useState(EMPTY);
  const [category, setCategory] = useState("");
  const [note, setNote] = useState("");
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [submitLifecycle, setSubmitLifecycle] = useState<ActionLifecycle>("idle");
  const serviceList = useBackendList("services", token, baseUrl);
  const reasonList = useBackendList("reasons", token, baseUrl);
  const [creating, setCreating] = useState<"service" | "reason" | null>(null);

  const load = useCallback(async () => {
    if (!token) { setEvents([]); setEffective(null); return; }
    const [list, settings] = await Promise.all([api.listRollbacks(token), api.getSettings(token)]);
    if (list.success) setEvents(list.data);
    if (settings.success) setEffective(settings.data);
    const failed = !list.success ? list.error : !settings.success ? settings.error : null;
    setNotice(failed ? { ok: false, text: failed.message } : null);
  }, [api, token]);

  useEffect(() => { void load(); }, [load]);
  useEffect(() => {
    if (!runId || !token) { setTarget(null); return; }
    let alive = true;
    setTarget("loading");
    void api.getTarget(token, runId).then((res) => { if (alive) setTarget(res.success ? res.data : "failed"); });
    return () => { alive = false; };
  }, [api, runId, token]);

  const save = async (changes: Record<string, unknown>) => {
    if (!effective) return false;
    const res = await api.saveSettings(token, effective.version, changes);
    if (res.success) setEffective(res.data);
    setNotice(res.success ? { ok: true, text: "Settings saved." } : { ok: false, text: res.error.message });
    return res.success;
  };

  const executeRollback = async () => {
    setConfirmOpen(false);
    setSubmitLifecycle("loading");
    const res = await api.trigger(token, buildTriggerBody(form, runId));
    if (!res.success) {
      setSubmitLifecycle("error");
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setSubmitLifecycle("created");
    setForm(EMPTY);
    setRunId("");
    setCategory("");
    setNote("");
    await load();
    setNotice({ ok: true, text: `Rollback ${res.data.publicId} started.` });
  };

  const submit = (ev: React.FormEvent) => {
    ev.preventDefault();
    setConfirmOpen(true);
  };

  const activity = (
    <Paper withBorder p={16} w="100%">
      <Stack gap={8}>
        <SectionHeader
          title="Recent rollbacks"
          badge={<InfoHint subject="Recent rollbacks" text={ROLLBACK_HINTS.recent} />}
          count={events.length}
          actions={<AppButton compact intent="secondary" disabled={!token} onClick={() => void load()}>Refresh</AppButton>}
        />
        {events.length === 0 ? <Alert p={8} variant="light" color="gray">{token ? "No rollbacks yet for your tenant." : "Sign in under Access to see rollbacks."}</Alert> : (
          <Table.ScrollContainer minWidth={720}>
            <Table striped highlightOnHover fz="sm" verticalSpacing={8}>
              <Table.Thead>
                <Table.Tr>
                  {["Service", "Status", "Mode", "From → to", "Reason", "Started"].map((h) => (
                    <Table.Th key={h}>{h}</Table.Th>
                  ))}
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {events.map((r) => (
                  <Table.Tr key={r.publicId}>
                    <Table.Td>{r.serviceName}</Table.Td>
                    <Table.Td><Badge size="xs" variant="light" color={r.status === "ROLLED_BACK" ? "green" : r.status === "FAILED" ? "red" : "orange"}>{word(r.status)}</Badge></Table.Td>
                    <Table.Td>{r.mode}</Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}><Code>{r.abortedSha.slice(0, 7)}</Code> → <Code>{r.targetSha.slice(0, 7)}</Code></Table.Td>
                    <Table.Td>{r.reason}{r.revertPrUrl?.startsWith("https://") && <> · <Anchor size="xs" href={r.revertPrUrl} target="_blank" rel="noreferrer">revert pull request</Anchor></>}</Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{new Date(r.createdAt).toLocaleString()}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
      </Stack>
    </Paper>
  );

  const set = (patch: Partial<TriggerRollbackModel>) => {
    if (submitLifecycle !== "idle") setSubmitLifecycle("idle");
    setForm({ ...form, ...patch });
  };
  const ready = Boolean(token) && canTriggerRollback(form, runId, typeof target === "object" ? target : null);

  const trigger = (
    <>
      <form onSubmit={submit}>
      <Stack gap={16} w="100%">
        <Paper withBorder p={16} w="100%">
          <Stack gap={8}>
            <SectionHeader title={ROLLBACK_RUN.runLabel} badge={<InfoHint subject={ROLLBACK_RUN.runLabel} text={ROLLBACK_RUN.runHint} />} />
            <AppSelect
              searchable
              clearable
              label={<LabelWithHint label={ROLLBACK_RUN.runLabel} hint={ROLLBACK_RUN.runHint} />}
              description={ROLLBACK_RUN.runDescription}
              placeholder={ROLLBACK_RUN.runPlaceholder}
              emptyMessage={ROLLBACK_RUN.runEmpty}
              data={deployRuns.map((o) => ({ value: o.id, label: o.label }))}
              value={runId || null}
              onChange={(v) => { setRunId(v ?? ""); if (submitLifecycle !== "idle") setSubmitLifecycle("idle"); }}
            />
            {runId && target === "loading" && <Text size="sm" role="status">{ROLLBACK_RUN.loading}</Text>}
            {runId && target === "failed" && <Alert p={8} color="yellow" role="status">{ROLLBACK_RUN.failed}</Alert>}
            {runId && target && typeof target === "object" && (
              <Stack gap={4} component="section" aria-label={ROLLBACK_RUN.previewTitle}>
                <Group gap={4} wrap="nowrap"><Text fw={600} size="sm">{ROLLBACK_RUN.previewTitle}</Text><InfoHint subject={ROLLBACK_RUN.previewTitle} text={ROLLBACK_RUN.previewHint} /></Group>
                <Text size="sm">{target.serviceName} · {target.environment}</Text>
                {!target.canRollBack && <Alert p={8} color="red" role="alert">{target.reason || ROLLBACK_RUN.noTarget}</Alert>}
                {([[ROLLBACK_RUN.currentLabel, target.current], [ROLLBACK_RUN.targetLabel, target.target]] as const).map(([title, r]) => r && (
                  <Stack key={title} gap={2}>
                    <Text size="xs" fw={600}>{title}</Text>
                    <Code className="tabular-nums" style={{ overflowWrap: "anywhere" }}>{r.imageRepository}@{r.imageDigest}</Code>
                    <Code className="tabular-nums">{r.commitSha.slice(0, 7)} {r.ref}</Code>
                  </Stack>
                ))}
              </Stack>
            )}
            {!runId && (
              <Group gap={4} wrap="nowrap">
                <AppButton compact intent="ghost" aria-expanded={manual} onClick={() => setManual((m) => !m)}>{manual ? ROLLBACK_RUN.manualHide : ROLLBACK_RUN.manualShow}</AppButton>
                <InfoHint subject={ROLLBACK_RUN.manualShow} text={ROLLBACK_RUN.manualHint} />
              </Group>
            )}
          </Stack>
        </Paper>
        {manual && !runId && <SimpleGrid cols={{ base: 1, lg: 2 }} spacing={16} verticalSpacing={16}>
          <Paper withBorder p={16} w="100%">
            <Stack gap={8}>
              <SectionHeader title="1. What is broken?" badge={<InfoHint subject="What is broken" text={ROLLBACK_HINTS.broken} />} />
              <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={8} verticalSpacing={8}>
                <AppSelect
                  required
                  searchable
                  clearable
                  label={<LabelWithHint label="Service" hint={ROLLBACK_HINTS.service} />}
                  description="Manage this list under Master data"
                  placeholder="Choose a service"
                  data={withCreateOption(serviceList.options, ROLLBACK_CREATE_LABELS.service)}
                  emptyMessage={serviceList.error || ROLLBACK_CREATE_LABELS.noServices}
                  value={form.serviceName || null}
                  onChange={(v) => (v === CREATE_OPTION_VALUE ? setCreating("service") : set({ serviceName: v ?? "" }))}
                />
                <AppTextInput
                  required
                  clearable
                  label={<LabelWithHint label="Rollout ID" hint={ROLLBACK_HINTS.rollout} />}
                  description="The release being undone"
                  value={form.rolloutId}
                  onChange={(e) => set({ rolloutId: e.currentTarget.value })}
                />
              </SimpleGrid>
            </Stack>
          </Paper>
          <Paper withBorder p={16} w="100%">
            <Stack gap={8}>
              <SectionHeader title="2. Which versions?" badge={<InfoHint subject="Which versions" text={ROLLBACK_HINTS.versions} />} />
              <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={8} verticalSpacing={8}>
                <AppTextInput
                  required
                  clearable
                  copyable
                  label={<LabelWithHint label="Bad commit" hint={ROLLBACK_HINTS.badCommit} />}
                  description="The version to remove"
                  placeholder="Enter the revision to roll back from"
                  styles={{ input: { fontFamily: "monospace" } }}
                  value={form.abortedSha}
                  onChange={(e) => set({ abortedSha: e.currentTarget.value.trim() })}
                />
                <AppTextInput
                  required
                  clearable
                  copyable
                  label={<LabelWithHint label="Good commit" hint={ROLLBACK_HINTS.goodCommit} />}
                  description="The version to restore"
                  placeholder="Enter the revision to roll back to"
                  styles={{ input: { fontFamily: "monospace" } }}
                  value={form.targetSha}
                  onChange={(e) => set({ targetSha: e.currentTarget.value.trim() })}
                />
              </SimpleGrid>
            </Stack>
          </Paper>
        </SimpleGrid>}
        <Paper withBorder p={16} w="100%">
          <Stack gap={8}>
            <SectionHeader title="3. Why, and when?" badge={<InfoHint subject="Why, and when" text={ROLLBACK_HINTS.why} />} />
            <SimpleGrid cols={{ base: 1, md: 2 }} spacing={8} verticalSpacing={8}>
              <AppSelect
                required
                searchable
                clearable
                label={<LabelWithHint label="Reason" hint={ROLLBACK_HINTS.reason} />}
                description="Primary incident category recorded in the rollback audit log"
                placeholder="Choose a reason"
                data={withCreateOption(reasonList.options, ROLLBACK_CREATE_LABELS.reason)}
                emptyMessage={reasonList.error || ROLLBACK_CREATE_LABELS.noReasons}
                value={category || null}
                onChange={(v) => { if (v === CREATE_OPTION_VALUE) { setCreating("reason"); return; } setCategory(v ?? ""); set({ reason: [v, note].filter(Boolean).join(": ") }); }}
              />
              <AppTextarea
                clearable
                showCount
                label={<LabelWithHint label="Notes (optional)" hint={ROLLBACK_HINTS.notes} />}
                description="Additional context for the on-call engineer and post-incident review"
                placeholder="Anything the next person should know"
                autosize
                minRows={2}
                value={note}
                onChange={(e) => { setNote(e.currentTarget.value); set({ reason: [category, e.currentTarget.value].filter(Boolean).join(": ") }); }}
              />
            </SimpleGrid>
            <Group justify="space-between" align="center" wrap="wrap" gap={8}>
              <AppSegmentedControl
                w={{ base: "100%", sm: "fit-content" }}
                aria-label="When"
                value={form.mode}
                onChange={(v) => set({ mode: v as TriggerRollbackModel["mode"] })}
                data={[{ value: "CANARY_ABORT", label: "During the canary" }, { value: "POST_PROMOTION", label: "After full release" }]}
              />
              <AppSwitch
                label={<LabelWithHint label="The old version can read data written by the new one" hint={ROLLBACK_HINTS.oldReadsNew} />}
                description="Required to roll back after a full release"
                checked={form.newWritesReadableByOldVersion}
                onChange={(e) => set({ newWritesReadableByOldVersion: e.currentTarget.checked })}
              />
            </Group>
          </Stack>
        </Paper>
        {ready && <Alert p={8} color="orange">You are about to move live traffic of <b>{runId && typeof target === "object" && target ? target.serviceName : form.serviceName}</b> back to the previous good version.</Alert>}
        <Group justify="flex-end" gap={8}>
          <AppButton
            type="submit"
            color="red"
            lifecycle={submitLifecycle}
            loadingText="Starting rollback…"
            createdText="Rollback started"
            errorText="Rollback failed"
            disabled={!ready}
          >
            {token ? "Roll back" : "Sign in to roll back"}
          </AppButton>
        </Group>
      </Stack>
    </form>
    <CreateRecordDialog opened={creating === "service"} onClose={() => setCreating(null)} title={ROLLBACK_CREATE_LABELS.serviceTitle} path="/api/v1/services" token={token} onCreated={(v) => { void serviceList.reload(); if (typeof v.name === "string") set({ serviceName: v.name }); }} />
    <CreateReasonDialog opened={creating === "reason"} onClose={() => setCreating(null)} title={ROLLBACK_CREATE_LABELS.reasonTitle} labels={ROLLBACK_REASON_DIALOG} token={token} baseUrl={baseUrl} existingCodes={reasonList.options.map((o) => o.value)} onCreated={(code) => { void reasonList.reload(); setCategory(code); set({ reason: [code, note].filter(Boolean).join(": ") }); }} />
    <Modal
      opened={confirmOpen}
      onClose={() => setConfirmOpen(false)}
      title="Confirm live traffic rollback"
      centered
      radius="lg"
      padding={16}
      shadow="none"
      styles={{ content: { border: "1px solid var(--border-subtle)" } }}
    >
      <Stack gap={16}>
        <Text size="sm">
          Roll back <Code>{form.serviceName}</Code> to target commit <Code className="tabular-nums">{form.targetSha}</Code>? This moves live production traffic away from <Code className="tabular-nums">{form.abortedSha}</Code>.
        </Text>
        <Group justify="flex-end" gap={8} wrap="wrap">
          <AppButton intent="secondary" onClick={() => setConfirmOpen(false)}>Cancel</AppButton>
          <AppButton intent="danger" loading={submitLifecycle === "loading"} onClick={() => void executeRollback()}>Confirm rollback</AppButton>
        </Group>
      </Stack>
    </Modal>
  </>
  );

  return (
    <FeaturePage
      featureId="automated-rollback"
      console={trigger}
      consoleLabel="Roll back now"
      history={activity}
      status={<RollbackStatus api={api} token={token} events={events} reload={load} notify={(ok, text) => setNotice({ ok, text })} goTo={setTab} onSignIn={onSignIn} />}
      crumb="Delivery / Automated rollback"
      title="Automated rollback"
      subtitle="Undo a bad release and see where each rollback stands."
      badges={<Badge variant="dot" color={token ? "green" : "gray"}>{token ? "Live data" : "Not signed in"}</Badge>}
      specs={ROLLBACK_SETTINGS}
      settings={<SettingsPanel specs={ROLLBACK_SETTINGS} live={effective} onSave={save} {...(effective ? {} : { note: "Showing platform defaults. Sign in under Access to load and save your tenant's settings." })} />}
      tab={tab}
      onTab={setTab}
      notice={notice}
      token={token}
      onSignIn={onSignIn}
    />
  );
}

function useMemoApi(baseUrl: string): AutomatedRollbackHttpAdapter {
  return React.useMemo(() => new AutomatedRollbackHttpAdapter(baseUrl), [baseUrl]);
}
