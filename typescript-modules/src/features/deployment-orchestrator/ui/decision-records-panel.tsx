"use client";

import { useCallback, useEffect, useState } from "react";
import { Badge, Group, Paper, SimpleGrid, Stack, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppCheckbox, AppCheckboxGroup, AppNumberInput, AppSelect, AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { PersonAvatar, PersonName, usePeople } from "../../../shared/ui/people";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import type { Result } from "../../../shared/client-kernel/index";
import type { DecisionRecordApi } from "../adapter/deployment-orchestrator.decisions.adapter";
import { adoptSummary, decisionState, toDeadline, VOTE_LABELS, type DecisionMember, type DecisionRecordWire, type VoteChoice } from "../models/deployment-orchestrator.decision.model";
import { OrchestratorSectionCard } from "./orchestrator-panel";

type Write = (call: Promise<Result<DecisionRecordWire, Error>>) => Promise<boolean>;

const when = (iso: string) => <span title={iso}>{new Date(iso).toLocaleString()}</span>;

function NewDecisionForm({ token, members, supersedes, onCreate }: Readonly<{ token: string; members: DecisionMember[]; supersedes: DecisionRecordWire | null; onCreate: (input: Parameters<DecisionRecordApi["create"]>[0]) => Promise<boolean> }>) {
  const [title, setTitle] = useState(supersedes?.title ?? "");
  const [changeClass, setChangeClass] = useState(supersedes?.changeClass ?? "");
  const [subjectRef, setSubjectRef] = useState(supersedes?.subjectRef ?? "");
  const [voterIds, setVoterIds] = useState<string[]>([]);
  const [quorum, setQuorum] = useState<number | string>("");
  const [deadline, setDeadline] = useState("");
  const people = usePeople(token);
  const ready = Boolean(title.trim() && changeClass.trim() && voterIds.length && typeof quorum === "number" && quorum >= 1 && quorum <= voterIds.length && toDeadline(deadline));
  return (
    <Stack gap={UI_SPACE.sm}>
      <Text fw={600} size="sm">{supersedes ? `New version superseding v${supersedes.versionNo}` : "New change approval record"}</Text>
      <AppTextInput label="Title" value={title} onChange={(event) => setTitle(event.currentTarget.value)} />
      <AppTextInput label="Change class" value={changeClass} onChange={(event) => setChangeClass(event.currentTarget.value)} />
      <AppTextInput label="Change reference (optional)" value={subjectRef} onChange={(event) => setSubjectRef(event.currentTarget.value)} />
      <AppCheckboxGroup label="Eligible voters" value={voterIds} onChange={setVoterIds}>
        <Group gap={UI_SPACE.sm}>
          {members.map((member) => <AppCheckbox key={member.id} value={member.id} label={<PersonName people={people} subject={member.id} token={token} />} />)}
        </Group>
      </AppCheckboxGroup>
      {members.length === 0 && <Text size="sm" c="dimmed">No active members found in the identity directory.</Text>}
      <AppNumberInput label={`Yes votes needed (of ${voterIds.length} voters)`} value={quorum} onChange={setQuorum} min={1} max={voterIds.length || undefined} allowDecimal={false} />
      <AppTextInput type="datetime-local" label="Voting deadline" value={deadline} onChange={(event) => setDeadline(event.currentTarget.value)} />
      <Group justify="flex-end">
        <AppButton intent="primary" disabled={!ready} onClick={() => void onCreate({ title, changeClass, subjectRef, voterIds, quorum: Number(quorum), deadline: toDeadline(deadline), supersedesId: supersedes?.id })}>Open voting</AppButton>
      </Group>
    </Stack>
  );
}

function DecisionCard({ api, token, record, write, onSupersede }: Readonly<{ api: DecisionRecordApi; token: string; record: DecisionRecordWire; write: Write; onSupersede: () => void }>) {
  const [comment, setComment] = useState("");
  const [rationale, setRationale] = useState("");
  const [owner, setOwner] = useState<string | null>(null);
  const people = usePeople(token);
  const state = decisionState(record);
  const vote = (choice: VoteChoice) => void write(api.vote(record, choice, comment, token));
  return (
    <Stack gap={UI_SPACE.lg}>
      <Group justify="space-between">
        <Stack gap={0}>
          <Text fw={600}>{record.title} · v{record.versionNo}</Text>
          <Text size="xs" c="dimmed">{record.changeClass}{record.subjectRef ? ` · ${record.subjectRef}` : ""} · voting {record.votingClosed ? "closed" : "closes"} {when(record.deadline)}</Text>
        </Stack>
        <Badge variant="light">{state}</Badge>
      </Group>
      <Paper withBorder p={UI_SPACE.lg} radius="md">
        <Group justify="space-between">
          <Text fw={600} size="sm">Vote snapshot</Text>
          <Text size="xs" c="dimmed">Policy: {record.quorum} yes of {(record.voters ?? []).length} eligible</Text>
        </Group>
        <Text size="lg">{record.tally.yes} yes <Text span size="sm" c="dimmed">· {record.tally.no} no · {record.tally.abstain} abstain</Text></Text>
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.sm}>
          {(record.voters ?? []).map((voter) => (
            <Paper key={voter.id} withBorder p={UI_SPACE.sm} radius="md">
              <Group justify="space-between" wrap="nowrap">
                <Group gap={UI_SPACE.sm} wrap="nowrap">
                  <PersonAvatar people={people} subject={voter.id} token={token} />
                  <Stack gap={0}>
                    <Text size="sm">{voter.name}</Text>
                    {voter.comment && <Text size="xs" c="dimmed">“{voter.comment}”</Text>}
                  </Stack>
                </Group>
                <Text size="sm">{voter.choice ? VOTE_LABELS[voter.choice] : "Not voted"}</Text>
              </Group>
            </Paper>
          ))}
        </SimpleGrid>
      </Paper>
      {record.viewerEligible && !record.votingClosed && (
        <Stack gap={UI_SPACE.sm}>
          <AppTextarea label="Your comment (required for No)" value={comment} onChange={(event) => setComment(event.currentTarget.value)} />
          <Group justify="flex-end" gap={UI_SPACE.sm}>
            <AppButton intent="primary" onClick={() => vote("YES")}>Vote yes</AppButton>
            <AppButton intent="secondary" disabled={!comment.trim()} onClick={() => vote("NO")}>Vote no</AppButton>
            <AppButton intent="secondary" onClick={() => vote("ABSTAIN")}>Abstain</AppButton>
          </Group>
        </Stack>
      )}
      {state === "Adoptable" && (
        <Stack gap={UI_SPACE.sm}>
          <Text fw={600} size="sm">Record</Text>
          <AppTextarea label="Rationale" value={rationale} onChange={(event) => setRationale(event.currentTarget.value)} />
          <AppSelect label="Follow-up owner" placeholder="Choose an owner" value={owner} onChange={setOwner} data={(record.voters ?? []).map((voter) => ({ value: voter.id, label: voter.name }))}
            leftSection={owner ? <PersonAvatar people={people} subject={owner} token={token} size="xs" /> : undefined}
            renderOption={({ option }) => <Group gap={UI_SPACE.sm} wrap="nowrap"><PersonAvatar people={people} subject={option.value} token={token} /><Text size="sm">{option.label}</Text></Group>} />
          <Group justify="space-between">
            <Text size="xs" c="dimmed">{adoptSummary(record)}</Text>
            <AppButton intent="primary" disabled={!rationale.trim() || !owner} onClick={() => void write(api.adopt(record, rationale, owner ?? "", token))}>Record decision</AppButton>
          </Group>
        </Stack>
      )}
      {record.status === "ADOPTED" && (
        <Stack gap={UI_SPACE.sm}>
          <Text fw={600} size="sm">Record</Text>
          <Text size="sm">{record.rationale}</Text>
          <Text size="xs" c="dimmed" component="div">Follow-up owner: <PersonName people={people} subject={record.followUpOwnerId ?? ""} token={token} /> · adopted {record.adoptedAt && when(record.adoptedAt)}</Text>
          <Group justify="flex-end">
            <AppButton intent="secondary" onClick={onSupersede}>Reverse with a new version</AppButton>
          </Group>
        </Stack>
      )}
    </Stack>
  );
}

export function DecisionRecordsPanel({ api, token }: Readonly<{ api: DecisionRecordApi; token: string }>) {
  const [records, setRecords] = useState<DecisionRecordWire[]>([]);
  const [members, setMembers] = useState<DecisionMember[]>([]);
  const [selected, setSelected] = useState<string | null>(null);
  const [supersedes, setSupersedes] = useState<DecisionRecordWire | null>(null);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState("");
  const reload = useCallback(async () => {
    if (!token) return;
    const [list, people] = await Promise.all([api.list(token), api.members(token)]);
    if (list.success) setRecords(list.data);
    if (people.success) setMembers(people.data);
    const failed = [list, people].find((res) => !res.success);
    if (failed && !failed.success) setError(failed.error.message);
  }, [api, token]);
  useEffect(() => {
    void reload();
  }, [reload]);
  const write: Write = async (call) => {
    const res = await call;
    setError(res.success ? "" : res.error.message);
    if (res.success) setSelected(res.data.id);
    await reload();
    return res.success;
  };
  const record = records.find((item) => item.id === selected) ?? null;
  const open = (previous: DecisionRecordWire | null) => {
    setSupersedes(previous);
    setCreating(true);
  };
  return (
    <OrchestratorSectionCard title="Decision records" count={records.length} actions={<><AppButton compact intent="secondary" onClick={() => void reload()}>Refresh</AppButton><AppButton compact intent="secondary" onClick={() => (creating ? setCreating(false) : open(null))}>{creating ? "Cancel" : "New record"}</AppButton></>}>
      {error && <NoticeAlert notice={{ ok: false, text: error }} onClose={() => setError("")} />}
      {creating && <NewDecisionForm token={token} key={supersedes?.id ?? "new"} members={members} supersedes={supersedes} onCreate={async (input) => {
        const created = await write(api.create(input, token));
        if (created) setCreating(false);
        return created;
      }} />}
      {records.length === 0 ? (
        <Text size="sm" c="dimmed">No change approval records yet.</Text>
      ) : (
        <AppSelect label="Record" placeholder="Choose a record" value={selected} onChange={setSelected} data={records.map((item) => ({ value: item.id, label: `${item.title} · v${item.versionNo} · ${decisionState(item)}` }))} />
      )}
      {record && <DecisionCard key={record.id} api={api} token={token} record={record} write={write} onSupersede={() => open(record)} />}
    </OrchestratorSectionCard>
  );
}
