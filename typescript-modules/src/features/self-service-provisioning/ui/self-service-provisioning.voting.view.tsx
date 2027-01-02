"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { ActionIcon, Badge, Group, Paper, SimpleGrid, Stack, Text, ThemeIcon, UnstyledButton } from "@mantine/core";
import { IconCheckbox, IconPlus, IconX } from "@tabler/icons-react";
import { THEME_STATUS_COLOR } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { VotingHttpAdapter, VotingItemModel, VotingRoundInput, VotingRoundModel } from "../adapter/self-service-provisioning.voting.adapter";

type VoteHandler = (itemId: string, method: "POST" | "DELETE") => void;

function VotingItemRow({ item, round, problem, busy, onVote }: Readonly<{ item: VotingItemModel; round: VotingRoundModel; problem?: string; busy: boolean; onVote: VoteHandler }>) {
  return (
    <Paper radius="md" p={12} bg="var(--bg-surface)">
      <Group justify="space-between" wrap="wrap" gap={12}>
        <Stack gap={2} style={{ flex: 1, minWidth: 220 }}>
          <Text size="sm" fw={500}>{item.title}</Text>
          <Text size="xs" c="var(--text-muted)">{item.description}</Text>
        </Stack>
        <Group gap={12} wrap="nowrap">
          <Group gap={6} wrap="wrap">
            {Array.from({ length: item.myVotes }, (_, i) => (
              <UnstyledButton key={i} aria-label={`Take back a vote from ${item.title}`} disabled={busy || round.closed} onClick={() => onVote(item.id, "DELETE")}
                w={16} h={16} style={{ borderRadius: "50%", background: "var(--mantine-primary-color-filled)" }} />
            ))}
          </Group>
          <Text size="xs" c="var(--text-muted)" className="tabular-nums">{item.myVotes} of {round.maxVotesPerItem}</Text>
          {round.closed
            ? <Badge variant="light" className="tabular-nums">{item.totalVotes ?? 0} total</Badge>
            : <AppButton intent="ghost" compact loading={busy} leftSection={<IconPlus size={14} />} aria-label={`Vote for ${item.title}`} onClick={() => onVote(item.id, "POST")}>Vote</AppButton>}
        </Group>
      </Group>
      {problem && <Paper mt={8} px={10} py={6} radius="sm" role="alert" bg={`var(--mantine-color-${THEME_STATUS_COLOR.danger}-light)`}><Text size="xs" c={THEME_STATUS_COLOR.danger}>{problem}</Text></Paper>}
    </Paper>
  );
}

export function VotingRoundCard({ round, problem, busy, onVote }: Readonly<{ round: VotingRoundModel; problem?: { itemId: string; text: string }; busy: boolean; onVote: VoteHandler }>) {
  const inHand = round.votesPerPerson - (round.items ?? []).reduce((sum, item) => sum + item.myVotes, 0);
  const closes = new Date(round.closesAt);
  const status = round.closed ? "Closed" : inHand === 0 ? "All votes cast" : `${inHand} in hand`;
  return (
    <Paper withBorder p={16} radius="lg" w="100%">
      <Stack gap={12}>
        <Group justify="space-between" align="flex-start" wrap="wrap" gap={8}>
          <Group gap={12} wrap="nowrap">
            <ThemeIcon variant="default" size="lg"><IconCheckbox size={18} /></ThemeIcon>
            <Stack gap={0}>
              <Text fw={600}>{round.title} · vote</Text>
              <Text size="xs" c="var(--text-muted)" title={closes.toISOString()}>
                {round.votesPerPerson} votes each, at most {round.maxVotesPerItem} on one idea · closes {closes.toLocaleString(undefined, { weekday: "short", month: "short", day: "numeric", hour: "numeric", minute: "2-digit" })}
              </Text>
            </Stack>
          </Group>
          <Badge variant="dot" color={THEME_STATUS_COLOR.neutral}>{status}</Badge>
        </Group>
        <Paper radius="md" p={12} bg="var(--bg-canvas)">
          <Stack gap={8}>
            <Stack gap={0}>
              <Text size="xs"><b>Your votes</b> · {inHand} of {round.votesPerPerson} in hand</Text>
              <Text fz={11} c="var(--text-muted)">{round.closed ? "Voting is closed." : "Press a placed vote to take it back."}</Text>
            </Stack>
            {(round.items ?? []).map((item) => (
              <VotingItemRow key={item.id} item={item} round={round} busy={busy} onVote={onVote} problem={problem?.itemId === item.id ? problem.text : undefined} />
            ))}
          </Stack>
        </Paper>
      </Stack>
    </Paper>
  );
}

const EMPTY_ITEM = { title: "", description: "" };

function NewRoundForm({ busy, onCreate }: Readonly<{ busy: boolean; onCreate: (input: VotingRoundInput) => void }>) {
  const [title, setTitle] = useState("");
  const [perPerson, setPerPerson] = useState<number | "">("");
  const [perItem, setPerItem] = useState<number | "">("");
  const [closesAt, setClosesAt] = useState("");
  const [items, setItems] = useState([EMPTY_ITEM]);
  const setItem = (index: number, patch: Partial<typeof EMPTY_ITEM>) => setItems((all) => all.map((item, i) => (i === index ? { ...item, ...patch } : item)));
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    onCreate({
      title: title.trim(),
      votesPerPerson: Number(perPerson),
      maxVotesPerItem: Number(perItem),
      closesAt: closesAt ? new Date(closesAt).toISOString() : "",
      items: items.map((item) => ({ title: item.title.trim(), description: item.description.trim() }))
    });
  };
  return (
    <form onSubmit={submit}>
      <Stack gap={8}>
        <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={8}>
          <AppTextInput label="Round title" required value={title} onChange={(e) => setTitle(e.currentTarget.value)} />
          <AppNumberInput label="Votes per person" required allowDecimal={false} min={1} value={perPerson} onChange={(v) => setPerPerson(v === "" ? "" : Number(v))} />
          <AppNumberInput label="Most votes on one idea" required allowDecimal={false} min={1} value={perItem} onChange={(v) => setPerItem(v === "" ? "" : Number(v))} />
          <AppTextInput label="Voting closes" type="datetime-local" required value={closesAt} onChange={(e) => setClosesAt(e.currentTarget.value)} />
        </SimpleGrid>
        {items.map((item, i) => (
          <Group key={i} gap={8} align="flex-end" wrap="nowrap">
            <AppTextInput label={`Idea ${i + 1}`} required value={item.title} onChange={(e) => setItem(i, { title: e.currentTarget.value })} style={{ flex: 1 }} />
            <AppTextInput label="Details" value={item.description} onChange={(e) => setItem(i, { description: e.currentTarget.value })} style={{ flex: 2 }} />
            <ActionIcon variant="subtle" aria-label={`Remove idea ${i + 1}`} disabled={items.length === 1} onClick={() => setItems((all) => all.filter((_, at) => at !== i))}><IconX size={14} /></ActionIcon>
          </Group>
        ))}
        <Group justify="space-between" gap={8}>
          <AppButton intent="secondary" compact leftSection={<IconPlus size={14} />} onClick={() => setItems((all) => [...all, EMPTY_ITEM])}>Add idea</AppButton>
          <AppButton type="submit" loading={busy}>Create round</AppButton>
        </Group>
      </Stack>
    </form>
  );
}

export function VotingPanel({ token, baseUrl }: Readonly<{ token: string; baseUrl: string }>) {
  const api = useMemo(() => new VotingHttpAdapter(baseUrl), [baseUrl]);
  const [rounds, setRounds] = useState<readonly VotingRoundModel[]>([]);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [problem, setProblem] = useState<{ roundId: string; itemId: string; text: string }>();
  const [creating, setCreating] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    const res = await api.list(token);
    if (res.success) setRounds(res.data);
    else setNotice({ ok: false, text: res.error.message });
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const create = async (input: VotingRoundInput) => {
    setBusy(true);
    const res = await api.create(token, input);
    setBusy(false);
    setNotice(res.success ? null : { ok: false, text: res.error.message });
    if (!res.success) return;
    setCreating(false);
    await load();
  };

  const vote = async (roundId: string, itemId: string, method: "POST" | "DELETE") => {
    setBusy(true);
    const res = await api.changeVote(token, roundId, itemId, method);
    setBusy(false);
    setProblem(res.success ? undefined : { roundId, itemId, text: res.error.message });
    if (res.success) setRounds((all) => all.map((r) => (r.id === roundId ? res.data : r)));
    else await load();
  };

  return (
    <Stack gap={12} w="100%">
      <SectionHeader
        title="Priority voting"
        count={rounds.length}
        actions={<AppButton intent="secondary" compact onClick={() => setCreating((open) => !open)}>{creating ? "Cancel" : "New voting round"}</AppButton>}
      />
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      {creating && <Paper withBorder p={16}><NewRoundForm busy={busy} onCreate={(input) => void create(input)} /></Paper>}
      {rounds.map((round) => (
        <VotingRoundCard key={round.id} round={round} busy={busy} problem={problem?.roundId === round.id ? problem : undefined} onVote={(itemId, method) => void vote(round.id, itemId, method)} />
      ))}
      {!rounds.length && !creating && <Text size="sm" c="var(--text-muted)">No voting rounds yet.</Text>}
    </Stack>
  );
}
