"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Alert, Badge, Group, Paper, Progress, SimpleGrid, Stack, Text } from "@mantine/core";
import { IconClipboardCheck, IconPlus, IconTrash } from "@tabler/icons-react";
import { THEME_STATUS_COLOR } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppCheckbox, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { PeoplePicker, PersonName, usePeople, type Person } from "../../../shared/ui/people";
import { NoticeAlert, type NoticeLike } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import type { IncidentManagementHttpAdapter } from "../adapter/incident-management.adapter";
import type { HandoffDTO, HandoffNoteDTO, HandoffSettingsDTO } from "../models/incident-management.model";

interface DraftNote {
  id: number;
  text: string;
  needsConfirmation: boolean;
  dueAt: string;
}

const when = (value: string) => new Date(value).toLocaleString();
const isOpen = (n: HandoffNoteDTO) => !n.readBackAt || (n.needsConfirmation && !n.confirmedAt);

function HandoffNoteCard({ note, people, token, locked, onReadBack, onConfirm }: Readonly<{
  note: HandoffNoteDTO;
  people: readonly Person[];
  token: string;
  locked: boolean;
  onReadBack: () => void;
  onConfirm: (ownerUserId: string) => void;
}>) {
  const [owner, setOwner] = useState("");
  const flagged = note.needsConfirmation && !note.confirmedAt;
  return (
    <Paper withBorder p={12} radius="md" style={flagged ? { borderColor: `var(--mantine-color-${THEME_STATUS_COLOR.warn}-6)` } : undefined}>
      <Stack gap={8}>
        <Group justify="space-between" wrap="nowrap" align="flex-start">
          <Text size="sm" style={{ overflowWrap: "anywhere" }}>{note.position}. {note.text}</Text>
          {flagged && <Badge variant="light" color={THEME_STATUS_COLOR.warn}>Needs confirmation</Badge>}
        </Group>
        {note.incidentId && (
          <Text size="xs" c="var(--text-muted)">
            Incident {note.incidentId} · {note.severity} · {note.stateAtSnapshot}
            {note.currentState !== note.stateAtSnapshot ? ` (now ${note.currentState})` : ""}
          </Text>
        )}
        {note.needsConfirmation && note.confirmedAt && (
          <Text size="xs" component="div">Check assigned to <PersonName people={people} subject={note.ownerUserId ?? ""} token={token} />{note.dueAt ? `, due ${when(note.dueAt)}` : ""}</Text>
        )}
        {flagged && !locked && (
          <Group gap={8} align="flex-end">
            <PeoplePicker token={token} label="Who checks it" value={owner} onChange={setOwner} />
            <AppCheckbox
              label={`I confirm the ${note.dueAt ? when(note.dueAt) : ""} check is assigned and will happen.`}
              checked={false}
              disabled={!owner}
              onChange={() => onConfirm(owner)}
            />
          </Group>
        )}
        <AppCheckbox label="Read back" checked={Boolean(note.readBackAt)} disabled={locked || Boolean(note.readBackAt)} onChange={onReadBack} />
      </Stack>
    </Paper>
  );
}

function HandoffDetail({ handoff, token, busy, onChange }: Readonly<{
  handoff: HandoffDTO;
  token: string;
  busy: boolean;
  onChange: (action: "read-back" | "confirm" | "accept", extra?: { position?: number; ownerUserId?: string }) => void;
}>) {
  const people = usePeople(token);
  const notes = handoff.notes ?? [];
  const accepted = handoff.state === "accepted";
  const read = notes.filter((n) => n.readBackAt).length;
  const open = notes.filter(isOpen).length;
  const tasks = notes.filter((n) => n.needsConfirmation);
  return (
    <Stack gap={12}>
      <SimpleGrid cols={{ base: 1, md: 2 }} spacing={12}>
        <Stack gap={8}>
          <SectionHeader title="Handoff notes" count={notes.length} />
          {notes.map((note) => (
            <HandoffNoteCard
              key={note.position}
              note={note}
              people={people}
              token={token}
              locked={accepted || busy}
              onReadBack={() => onChange("read-back", { position: note.position })}
              onConfirm={(ownerUserId) => onChange("confirm", { position: note.position, ownerUserId })}
            />
          ))}
          {!notes.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>This handoff has no notes.</Alert>}
        </Stack>
        <Paper withBorder p={12} radius="md">
          <Stack gap={10}>
            <Text size="sm" component="div">From <PersonName people={people} subject={handoff.fromUserId} token={token} /> · {when(handoff.createdAt)}</Text>
            <Text size="sm" component="div">To <PersonName people={people} subject={handoff.toUserId} token={token} /></Text>
            <Text size="xs">Read back {read} of {notes.length} notes</Text>
            <Progress value={notes.length ? (read / notes.length) * 100 : 100} aria-label="Notes read back" />
            <Text size="sm" fw={600}>Accepting records</Text>
            <Text size="xs" component="div">Recipient <PersonName people={people} subject={handoff.toUserId} token={token} />: {handoff.acceptedAt ? when(handoff.acceptedAt) : "on accept"}</Text>
            {tasks.map((n) => (
              <Text size="xs" component="div" key={n.position}>
                Task {n.dueAt ? when(n.dueAt) : ""}: {n.text} · {n.ownerUserId ? <PersonName people={people} subject={n.ownerUserId} token={token} /> : "owner not picked yet"}
              </Text>
            ))}
          </Stack>
        </Paper>
      </SimpleGrid>
      <Group justify="space-between" wrap="wrap">
        <Text size="sm" c="var(--text-muted)">
          {accepted ? "Handoff accepted." : open ? `${open} notes still open. Read back every note and confirm every flagged check.` : "Ready to accept."}
        </Text>
        <AppButton loading={busy} disabled={accepted || open > 0} onClick={() => onChange("accept")}>Accept handoff</AppButton>
      </Group>
    </Stack>
  );
}

function CreateHandoffForm({ token, busy, onCreate }: Readonly<{
  token: string;
  busy: boolean;
  onCreate: (toUserId: string, notes: readonly DraftNote[]) => Promise<boolean>;
}>) {
  const [to, setTo] = useState("");
  const [notes, setNotes] = useState<readonly DraftNote[]>([]);
  const [nextId, setNextId] = useState(0);
  const edit = (id: number, patch: Partial<DraftNote>) => setNotes((all) => all.map((n) => (n.id === id ? { ...n, ...patch } : n)));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (to && await onCreate(to, notes)) {
      setTo("");
      setNotes([]);
    }
  };

  return (
    <form onSubmit={(e) => void submit(e)}>
      <Stack gap={10}>
        <PeoplePicker token={token} label="Hand off to" description="The incoming responder. Open incidents are added automatically." required value={to} onChange={setTo} />
        {notes.map((n) => (
          <Group key={n.id} gap={8} align="flex-end">
            <AppTextInput label="Note" required value={n.text} onChange={(e) => edit(n.id, { text: e.currentTarget.value })} style={{ flex: 1 }} />
            <AppCheckbox label="Needs confirmation" checked={n.needsConfirmation} onChange={(e) => edit(n.id, { needsConfirmation: e.currentTarget.checked })} />
            {n.needsConfirmation && (
              <AppTextInput label="Due" type="datetime-local" required value={n.dueAt} onChange={(e) => edit(n.id, { dueAt: e.currentTarget.value })} />
            )}
            <AppButton compact intent="ghost" aria-label="Remove note" onClick={() => setNotes((all) => all.filter((x) => x.id !== n.id))}>
              <IconTrash size={14} aria-hidden="true" />
            </AppButton>
          </Group>
        ))}
        <Group justify="space-between">
          <AppButton
            compact
            intent="secondary"
            leftSection={<IconPlus size={12} aria-hidden="true" />}
            onClick={() => {
              setNotes((all) => [...all, { id: nextId, text: "", needsConfirmation: false, dueAt: "" }]);
              setNextId(nextId + 1);
            }}
          >
            Add note
          </AppButton>
          <AppButton type="submit" loading={busy}>Create handoff</AppButton>
        </Group>
      </Stack>
    </form>
  );
}

function EscalationSettings({ api, token }: Readonly<{ api: IncidentManagementHttpAdapter; token: string }>) {
  const [saved, setSaved] = useState<HandoffSettingsDTO | null>(null);
  const [grace, setGrace] = useState("");
  const [target, setTarget] = useState("");
  const [notice, setNotice] = useState<NoticeLike | null>(null);
  const [busy, setBusy] = useState(false);

  const apply = useCallback((next: HandoffSettingsDTO) => {
    setSaved(next);
    setGrace(next.graceMinutes === null ? "" : String(next.graceMinutes));
    setTarget(next.notifyTarget);
  }, []);

  const load = useCallback(async () => {
    const res = await api.getHandoffSettings(token);
    if (res.success) apply(res.data);
    else setNotice({ ok: false, text: res.error.message });
  }, [api, token, apply]);

  useEffect(() => {
    void load();
  }, [load]);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!saved || !target) return;
    setBusy(true);
    const res = await api.saveHandoffSettings(token, Number(grace), target, saved.version);
    setBusy(false);
    if (res.success) {
      apply(res.data);
      setNotice({ ok: true, text: "Escalation setting saved." });
    } else {
      setNotice({ ok: false, text: res.error.message });
    }
  };

  return (
    <form onSubmit={(e) => void save(e)}>
      <Stack gap={8}>
        {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
        <SectionHeader title="Escalation of unaccepted handoffs" subtitle={saved?.version ? "Pages the target once." : "Not set: nothing escalates."} />
        {saved && !(saved.targets ?? []).length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No pager target is configured for your tenant.</Alert>}
        <Group gap={8} align="flex-end">
          <AppTextInput label="Grace period (minutes)" type="number" min={1} step={1} required value={grace} onChange={(e) => setGrace(e.currentTarget.value)} />
          <AppSelect label="Notify (pager target)" required data={[...(saved?.targets ?? [])]} value={target || null} onChange={(v) => setTarget(v ?? "")} />
          <AppButton type="submit" loading={busy} disabled={!saved || !target}>Save</AppButton>
        </Group>
      </Stack>
    </form>
  );
}

export function OncallHandoffPanel({ api, token }: Readonly<{ api: IncidentManagementHttpAdapter; token: string }>) {
  const [items, setItems] = useState<readonly HandoffDTO[]>([]);
  const [cursor, setCursor] = useState("");
  const [current, setCurrent] = useState<HandoffDTO | null>(null);
  const [notice, setNotice] = useState<NoticeLike | null>(null);
  const [busy, setBusy] = useState(false);
  const people = usePeople(token);
  const fail = (error: Error) => setNotice({ ok: false, text: error.message });

  const load = useCallback(async (after = "") => {
    const res = await api.listHandoffs(token, { cursor: after || undefined });
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setItems((all) => (after ? [...all, ...res.data.items] : res.data.items));
    setCursor(res.data.hasMore ? res.data.nextCursor : "");
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const show = async (handoffId: string) => {
    const res = await api.getHandoff(token, handoffId);
    if (res.success) setCurrent(res.data);
    else fail(res.error);
  };

  const create = async (toUserId: string, notes: readonly DraftNote[]) => {
    setBusy(true);
    const res = await api.createHandoff(token, {
      toUserId,
      notes: notes.map((n) => ({
        text: n.text.trim(),
        needsConfirmation: n.needsConfirmation,
        ...(n.needsConfirmation ? { dueAt: new Date(n.dueAt).toISOString() } : {})
      }))
    });
    setBusy(false);
    if (!res.success) {
      fail(res.error);
      return false;
    }
    setNotice(null);
    setCurrent(res.data);
    await load();
    return true;
  };

  const change = async (action: "read-back" | "confirm" | "accept", extra?: { position?: number; ownerUserId?: string }) => {
    if (!current) return;
    setBusy(true);
    const res = await api.changeHandoff(token, action, current, extra);
    setBusy(false);
    if (!res.success) {
      fail(res.error);
      await show(current.handoffId);
      return;
    }
    setNotice(null);
    setCurrent(res.data);
    if (action === "accept") await load();
  };

  return (
    <Stack gap={16}>
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      <Paper withBorder p={16}>
        <EscalationSettings api={api} token={token} />
      </Paper>
      <Paper withBorder p={16}>
        <Stack gap={12}>
          <SectionHeader title="New shift handoff" icon={<IconClipboardCheck size={15} aria-hidden="true" />} />
          <CreateHandoffForm token={token} busy={busy} onCreate={create} />
        </Stack>
      </Paper>
      <Paper withBorder p={16}>
        <Stack gap={8}>
          <SectionHeader title="Shift handoffs" count={items.length} actions={<AppButton compact intent="secondary" onClick={() => void load()}>Refresh</AppButton>} />
          {items.map((h) => (
            <Group key={h.handoffId} justify="space-between" wrap="wrap">
              <Text size="sm" component="div"><PersonName people={people} subject={h.fromUserId} token={token} /> to <PersonName people={people} subject={h.toUserId} token={token} /> · {when(h.createdAt)}</Text>
              <Group gap={8}>
                {h.escalatedAt && <Badge variant="light" color={THEME_STATUS_COLOR.warn}>Escalated</Badge>}
                <Badge variant="dot" color={h.state === "accepted" ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.pending}>{h.state}</Badge>
                <AppButton compact intent="ghost" onClick={() => void show(h.handoffId)}>Open</AppButton>
              </Group>
            </Group>
          ))}
          {!items.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No handoffs yet.</Alert>}
          {cursor && <AppButton compact intent="secondary" w="fit-content" onClick={() => void load(cursor)}>Load more</AppButton>}
        </Stack>
      </Paper>
      {current && (
        <Paper withBorder p={16}>
          <HandoffDetail token={token} key={current.handoffId} handoff={current} busy={busy} onChange={(action, extra) => void change(action, extra)} />
        </Paper>
      )}
    </Stack>
  );
}
