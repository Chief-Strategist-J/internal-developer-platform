/**
 * Blueprint: active incidents card: open count, the most severe incident with commander and timeline,
 * the other open ones, and what was resolved today.
 * Invariants: a commander is never guessed; a refused update shows the server's message beside the field.
 */
"use client";

import { useCallback, useState } from "react";
import { Box, Group, Modal, Skeleton, Stack, Text, Textarea } from "@mantine/core";
import { IconActivityHeartbeat, IconAlertCircle, IconBell, IconExternalLink, IconMessage, IconPoint, IconUserCheck } from "@tabler/icons-react";
import { FieldProblem } from "../../../shared/errors/problem";
import { AppButton } from "../../../shared/ui/action-button";
import { MemberAvatar } from "../../../shared/ui/member-avatar";
import { usePeople, type Person } from "../../../shared/ui/people";
import { CARD_TEXT, ROW_GAP, ROW_HEIGHT, TIMELINE_ROWS } from "../../../shared/constants/overview.constants";
import { ErrorState, ProblemAlert } from "../../../shared/ui/problem-alert";
import { pendingMark, Pill, useCardLoad, utcTime, WatchCard, type CardLoad, type Tone } from "../../../shared/ui/watch-card";
import { getIncidentOverview, getTimeline, postUpdate } from "../adapter/overview-incidents.adapter";
import { formatDuration, timelineText, type IncidentOverview, type OpenIncident, type TimelineItem } from "../models/overview-incidents.model";

const SEVERITY: Record<OpenIncident["severity"], Tone> = { sev1: "red", sev2: "red", sev3: "yellow", sev4: "gray" };
const STATE: Record<OpenIncident["state"], { label: string; tone: Tone }> = {
  declared: { label: "Declared", tone: "red" },
  on_call_paged: { label: "On call paged", tone: "yellow" },
  acknowledged: { label: "Acknowledged", tone: "yellow" },
  monitoring: { label: "Monitoring", tone: "blue" },
  resolved: { label: "Resolved", tone: "green" }
};
const LINE_ICON: Record<string, { Icon: typeof IconBell; tone: Tone }> = {
  operator_update: { Icon: IconActivityHeartbeat, tone: "blue" },
  acknowledged: { Icon: IconUserCheck, tone: "yellow" },
  created: { Icon: IconAlertCircle, tone: "red" },
  alert: { Icon: IconAlertCircle, tone: "red" }
};
const find = (people: readonly Person[], id: string) => people.find((p) => p.userId === id || p.subject === id);

function PostUpdate({ incident, onClose, onPost }: Readonly<{ incident: OpenIncident; onClose: () => void; onPost: (message: string) => Promise<void> }>) {
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<FieldProblem>();
  const send = async () => {
    setBusy(true);
    setRefused(undefined);
    try {
      await onPost(message.trim());
      onClose();
    } catch (e) {
      setRefused(e instanceof FieldProblem ? e : new FieldProblem(e instanceof Error ? e.message : String(e), {}));
      setBusy(false);
    }
  };
  return (
    <Modal opened onClose={onClose} title={`Post update: ${incident.title}`}>
      <form onSubmit={(e) => { e.preventDefault(); void send(); }}>
        <Stack gap={8}>
          <Textarea label="Update" required autosize minRows={3} value={message} error={refused?.fields["message"]} onChange={(e) => setMessage(e.currentTarget.value)} />
          {refused && !refused.fields["message"] && <ProblemAlert problem={{ detail: refused.message }} />}
          <Group justify="flex-end">
            <AppButton compact type="submit" loading={busy} disabled={!message.trim()}>Post</AppButton>
          </Group>
        </Stack>
      </form>
    </Modal>
  );
}

function Timeline({ log, people }: Readonly<{ log: CardLoad<readonly TimelineItem[]>; people: readonly Person[] }>) {
  const items = log.data;
  if (!items) {
    return (
      <Box mih={TIMELINE_ROWS * (ROW_HEIGHT + ROW_GAP)}>
        {log.error ? <ErrorState problem={log.error} onRetry={log.reload} /> : <Skeleton height={TIMELINE_ROWS * ROW_HEIGHT} />}
      </Box>
    );
  }
  const newest = [...items].sort((a, b) => Date.parse(b.occurredAt) - Date.parse(a.occurredAt)).slice(0, TIMELINE_ROWS);
  return (
    <Stack component="ol" gap={ROW_GAP} mih={TIMELINE_ROWS * (ROW_HEIGHT + ROW_GAP)} m={0} p={0} aria-label="Incident timeline" style={{ listStyle: "none" }}>
      {newest.map((item, i) => {
        const { Icon, tone } = LINE_ICON[item.kind] ?? { Icon: IconPoint, tone: "gray" as const };
        return (
          <Group component="li" key={`${item.occurredAt}-${i}`} gap={8} wrap="nowrap" align="flex-start">
            <Text className="watch-sub" w={34} style={{ flexShrink: 0 }}>{utcTime(item.occurredAt)}</Text>
            <Icon size={14} color={`var(--mantine-color-${tone}-5)`} style={{ flexShrink: 0 }} aria-hidden="true" />
            <Text className="watch-row" style={{ overflowWrap: "anywhere" }}>{timelineText(item, (s) => find(people, s)?.displayName ?? s)}{pendingMark(item) ? ` (${pendingMark(item)})` : ""}</Text>
          </Group>
        );
      })}
    </Stack>
  );
}

function Body({ data, token, baseUrl, onOpen, reload }: Readonly<{ data: IncidentOverview; token: string; baseUrl: string; onOpen?: () => void; reload: () => void }>) {
  const people = usePeople(token);
  const [posting, setPosting] = useState(false);
  const [first, ...others] = data.open;
  const incidentId = first?.incidentId ?? "";
  // A new card answer gives the reader a new identity, so the timeline is read again while the old lines stay.
  const read = useCallback(async () => (incidentId && data.asOf ? getTimeline(baseUrl, token, incidentId) : []), [baseUrl, token, incidentId, data.asOf]);
  const log = useCardLoad(["incident-timeline", baseUrl, token, incidentId].join("|"), read);
  const post = async (message: string) => {
    await log.mutate((lines) => {
      const line = { kind: "operator_update", detail: { note: message }, occurredAt: new Date().toISOString(), pending: CARD_TEXT.saving };
      return [...lines, line];
    }, () => postUpdate(baseUrl, token, incidentId, message));
    reload();
  };
  const commander = first?.commanderUserId ? find(people, first.commanderUserId) : undefined;
  const commanderName = commander?.displayName ?? first?.commanderUserId ?? "Unassigned";
  return (
    <Stack gap={10}>
      {!first && <Text size="sm" c="dimmed">No open incidents.</Text>}
      {first && (
        <>
          <Box>
            <Group gap={8} wrap="wrap">
              <Pill tone={SEVERITY[first.severity]}>{first.severity.toUpperCase()}</Pill>
              <Text className="watch-sub" title={first.incidentId}>{first.incidentId}</Text>
              <Pill tone={STATE[first.state].tone}>{STATE[first.state].label}</Pill>
            </Group>
            <Text size="sm" fw={600} mt={8}>{first.title}</Text>
            <Text className="watch-sub">{first.service} · started {utcTime(first.openedAt)} · open {formatDuration((Date.parse(data.asOf) - Date.parse(first.openedAt)) / 1000)}</Text>
          </Box>
          <Group gap={8} wrap="nowrap" role="group" aria-label={`Commander: ${commanderName}`}>
            <MemberAvatar name={commanderName} token={token} photoUrl={commander?.hasPhoto ? `/api/v1/identity/members/${encodeURIComponent(commander.userId)}/photo` : undefined} size={26} />
            <Box>
              <Text className="watch-row">{commanderName}</Text>
              <Text className="watch-sub">Commander</Text>
            </Box>
          </Group>
          <Timeline log={log} people={people} />
        </>
      )}
      {others.length > 0 && (
        <Stack component="ul" gap={4} m={0} p={0} aria-label="Other open incidents" style={{ listStyle: "none" }}>
          {others.map((i) => (
            <Group component="li" key={i.incidentId} gap={8} wrap="nowrap">
              <Pill tone={SEVERITY[i.severity]}>{i.severity.toUpperCase()}</Pill>
              <Text className="watch-row" truncate style={{ flex: 1 }}>{i.title}</Text>
              <Text className="watch-sub">{STATE[i.state].label}</Text>
            </Group>
          ))}
        </Stack>
      )}
      <Group justify="space-between" align="flex-start" wrap="nowrap" mt={4}>
        <Text className="watch-sub">Resolved today</Text>
        <Stack gap={2} align="flex-end">
          {(data.resolvedToday ?? []).length === 0 && <Text className="watch-row" c="dimmed">None</Text>}
          {(data.resolvedToday ?? []).map((i) => (
            <Text key={i.incidentId} className="watch-row" title={i.title}>{i.incidentId} · {i.severity.toUpperCase()} · {formatDuration(i.durationSeconds)}</Text>
          ))}
        </Stack>
      </Group>
      <Group gap={8}>
        {onOpen && <AppButton compact intent="secondary" className="watch-button" leftSection={<IconExternalLink size={14} aria-hidden="true" />} onClick={onOpen}>Open incident</AppButton>}
        {first && <AppButton compact color="dark" variant="white" className="watch-button watch-button-strong" leftSection={<IconMessage size={14} aria-hidden="true" />} onClick={() => setPosting(true)}>Post update</AppButton>}
      </Group>
      {posting && first && <PostUpdate incident={first} onClose={() => setPosting(false)} onPost={post} />}
    </Stack>
  );
}

export function ActiveIncidentsCard({ token, baseUrl, onOpen }: Readonly<{ token: string; baseUrl: string; onOpen?: () => void }>) {
  const load = useCardLoad(["overview-incidents.card:1", baseUrl, token].join("|"), useCallback(() => getIncidentOverview(baseUrl, token), [baseUrl, token]));
  return (
    <WatchCard
      size="tall"
      title="Active incidents"
      icon={<IconBell size={16} color="var(--mantine-color-grape-4)" aria-hidden="true" />}
      load={load}
      sub={() => "Open now · all services · times in UTC"}
      badge={(d) => <Pill tone={d.openCount ? "red" : "green"} icon={d.openCount ? "warn" : "check"}>{`${d.openCount} open`}</Pill>}
      asOf={(d) => d.asOf}
    >
      {(d) => <Body data={d} token={token} baseUrl={baseUrl} onOpen={onOpen} reload={load.reload} />}
    </WatchCard>
  );
}
