"use client";

import { word } from "../../../shared/utils.plain";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Anchor, Badge, Button, Code, Fieldset, Group, Paper, SegmentedControl, Select, SimpleGrid, Stack, Switch, Table, Textarea, TextInput, Title } from "@mantine/core";
import { useMasterData } from "../../../shared/master-data";
import { FeaturePage } from "../../../shared/ui/feature-page";
import { SettingsPanel } from "../../../shared/ui/settings-panel";
import { AutomatedRollbackHttpAdapter } from "../adapter/automated-rollback.adapter";
import { EffectiveSettingsModel, RollbackEventModel, TriggerRollbackModel } from "../models/automated-rollback.model";
import { ROLLBACK_SETTINGS } from "../models/automated-rollback.settings";
import { RollbackStatus } from "./automated-rollback.status";

const EMPTY: TriggerRollbackModel = { serviceName: "", rolloutId: "", abortedSha: "", targetSha: "", mode: "CANARY_ABORT", reason: "", newWritesReadableByOldVersion: false };
export function AutomatedRollbackViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new AutomatedRollbackHttpAdapter(baseUrl), [baseUrl]);
  const [tab, setTab] = useState("flow");
  const [events, setEvents] = useState<readonly RollbackEventModel[]>([]);
  const [effective, setEffective] = useState<EffectiveSettingsModel | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [form, setForm] = useState(EMPTY);
  const [category, setCategory] = useState("");
  const [note, setNote] = useState("");
  const master = useMasterData();

  const load = useCallback(async () => {
    if (!token) { setEvents([]); setEffective(null); return; }
    const [list, settings] = await Promise.all([api.listRollbacks(token), api.getSettings(token)]);
    if (list.success) setEvents(list.data);
    if (settings.success) setEffective(settings.data);
    const failed = !list.success ? list.error : !settings.success ? settings.error : null;
    setNotice(failed ? { ok: false, text: failed.message } : null);
  }, [api, token]);

  useEffect(() => { void load(); }, [load]);

  const save = async (changes: Record<string, unknown>) => {
    if (!effective) return false;
    const res = await api.saveSettings(token, effective.version, changes);
    if (res.success) setEffective(res.data);
    setNotice(res.success ? { ok: true, text: "Settings saved." } : { ok: false, text: res.error.message });
    return res.success;
  };

  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!window.confirm(`Roll back ${form.serviceName} to ${form.targetSha}? This moves live traffic.`)) return;
    const res = await api.trigger(token, form);
    if (!res.success) { setNotice({ ok: false, text: res.error.message }); return; }
    setForm(EMPTY);
    setCategory("");
    setNote("");
    await load();
    // Inside "How it works" the person moves on with Next, so stay there.
    setTab((current) => (current === "trigger" ? "activity" : current));
    setNotice({ ok: true, text: `Rollback ${res.data.publicId} started.` });
  };

  const activity = (
    <Paper withBorder p="md">
      <Stack gap="sm">
        <Group justify="space-between" wrap="wrap" gap="sm">
          <Title order={4}>Recent rollbacks</Title>
          <Button variant="default" size="xs" disabled={!token} onClick={() => void load()}>Refresh</Button>
        </Group>
        {events.length === 0 ? <Alert variant="light" color="gray">{token ? "No rollbacks yet for your tenant." : "Sign in under Access to see rollbacks."}</Alert> : (
          <Table.ScrollContainer minWidth={720}>
            <Table highlightOnHover>
              <Table.Thead><Table.Tr>{["Service", "Status", "Mode", "From → to", "Reason", "Started"].map((h) => <Table.Th key={h}>{h}</Table.Th>)}</Table.Tr></Table.Thead>
              <Table.Tbody>
                {events.map((r) => (
                  <Table.Tr key={r.publicId}>
                    <Table.Td>{r.serviceName}</Table.Td>
                    <Table.Td><Badge size="xs" variant="light" color={r.status === "ROLLED_BACK" ? "green" : r.status === "FAILED" ? "red" : "orange"}>{word(r.status)}</Badge></Table.Td>
                    <Table.Td>{r.mode}</Table.Td>
                    <Table.Td style={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}><Code>{r.abortedSha.slice(0, 7)}</Code> → <Code>{r.targetSha.slice(0, 7)}</Code></Table.Td>
                    <Table.Td>{r.reason}{r.revertPrUrl?.startsWith("https://") && <> · <Anchor href={r.revertPrUrl} target="_blank" rel="noreferrer">revert PR</Anchor></>}</Table.Td>
                    <Table.Td style={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}>{new Date(r.createdAt).toLocaleString()}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
      </Stack>
    </Paper>
  );

  const set = (patch: Partial<TriggerRollbackModel>) => setForm({ ...form, ...patch });
  const ready = Boolean(token && form.serviceName && form.rolloutId && form.abortedSha && form.targetSha && form.reason);

  const trigger = (
    <form onSubmit={(ev) => void submit(ev)}>
      <Stack>
        <Fieldset legend="1. What is broken?">
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <Select required searchable size="xs" label="Service" description="Manage this list under Master data" placeholder="Choose a service" data={master.values.services} value={form.serviceName || null} onChange={(v) => set({ serviceName: v ?? "" })} />
            <TextInput required label="Rollout ID" description="The release being undone" placeholder="rollout-42" value={form.rolloutId} onChange={(e) => set({ rolloutId: e.currentTarget.value })} />
          </SimpleGrid>
        </Fieldset>
        <Fieldset legend="2. Which versions?">
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <TextInput required label="Bad commit" description="The version to remove" placeholder="e.g. 9f3c1ab" styles={{ input: { fontFamily: "monospace" } }} value={form.abortedSha} onChange={(e) => set({ abortedSha: e.currentTarget.value.trim() })} />
            <TextInput required label="Good commit" description="The version to restore" placeholder="e.g. 41bd7e2" styles={{ input: { fontFamily: "monospace" } }} value={form.targetSha} onChange={(e) => set({ targetSha: e.currentTarget.value.trim() })} />
          </SimpleGrid>
        </Fieldset>
        <Fieldset legend="3. Why, and when?">
          <Stack>
            <Select required size="xs" label="Reason" placeholder="Choose a reason" data={master.values.reasons} value={category || null} onChange={(v) => { setCategory(v ?? ""); set({ reason: [v, note].filter(Boolean).join(": ") }); }} />
            <Textarea size="xs" label="Notes (optional)" placeholder="Anything the next person should know" autosize minRows={2} value={note} onChange={(e) => { setNote(e.currentTarget.value); set({ reason: [category, e.currentTarget.value].filter(Boolean).join(": ") }); }} />
            <SegmentedControl size="xs" w={{ base: "100%", sm: "fit-content" }} aria-label="When" value={form.mode} onChange={(v) => set({ mode: v as TriggerRollbackModel["mode"] })} data={[{ value: "CANARY_ABORT", label: "During the canary" }, { value: "POST_PROMOTION", label: "After full release" }]} />
            <Switch size="xs" label="The old version can read data written by the new one" description="Required to roll back after a full release" checked={form.newWritesReadableByOldVersion} onChange={(e) => set({ newWritesReadableByOldVersion: e.currentTarget.checked })} />
          </Stack>
        </Fieldset>
        {ready && <Alert color="orange">You are about to move live traffic of <b>{form.serviceName}</b> from <b>{form.abortedSha}</b> back to <b>{form.targetSha}</b>.</Alert>}
        <Group justify="flex-end">
          <Button type="submit" color="red" disabled={!ready}>{token ? "Roll back" : "Sign in to roll back"}</Button>
        </Group>
      </Stack>
    </form>
  );

  return (
    <FeaturePage
      featureId="automated-rollback"
      status={<RollbackStatus api={api} token={token} events={events} reload={load} notify={(ok, text) => setNotice({ ok, text })} goTo={setTab} onSignIn={onSignIn} />}
      crumb="Delivery / Automated rollback"
      title="Automated rollback"
      subtitle="Undo a bad release and see where each rollback stands."
      badges={<Badge size="xs" variant="dot" color={token ? "green" : "gray"}>{token ? "Live data" : "Not signed in"}</Badge>}
      specs={ROLLBACK_SETTINGS}
      settings={<SettingsPanel specs={ROLLBACK_SETTINGS} live={effective} onSave={save} {...(effective ? {} : { note: "Showing platform defaults. Sign in under Access to load and save your tenant's settings." })} />}
      extraTabs={[{ id: "activity", label: "History", content: activity }, { id: "trigger", label: "Roll back now", content: trigger }]}
      tab={tab}
      onTab={setTab}
      notice={notice}
    />
  );
}
