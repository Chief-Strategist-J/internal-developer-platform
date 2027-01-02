"use client";

import { useEffect, useState } from "react";
import { Alert, Badge, Grid, Group, Paper, SimpleGrid, Stack, Text, ThemeIcon, Title } from "@mantine/core";
import { IconAlertCircle, IconApps, IconBox, IconGitBranch, IconKey, IconPlugConnected, IconServer, IconStack2, IconUserMinus, IconUsersGroup } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSegmentedControl, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { MemberAvatar } from "../../../shared/ui/member-avatar";
import { usePeople, type Person } from "../../../shared/ui/people";
import { NoticeAlert, ProblemAlert } from "../../../shared/ui/problem-alert";
import type { IdentityIntegrationHttpAdapter, Offboarding, OffboardingPreview } from "../adapter/identity-integration.adapter";
import { blockerSummary, CATEGORY_NOUN, chosenTransfers, ownedRows, unassigned, type OwnedRow } from "./offboarding.model";

const ICONS: Readonly<Record<string, typeof IconBox>> = {
  services: IconStack2,
  repositories: IconGitBranch,
  servers: IconServer,
  connectors: IconPlugConnected,
  secrets: IconKey,
  clusters: IconBox,
  applications: IconStack2,
  infraProjects: IconServer,
  slos: IconBox,
  templates: IconBox
};

const when = (at: string) => new Date(at).toLocaleString(undefined, { weekday: "short", month: "short", day: "numeric", hour: "numeric", minute: "2-digit", timeZoneName: "short" });
const clock = (at: string) => new Date(at).toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });

interface ReceiverProps {
  readonly row: OwnedRow;
  readonly people: readonly Person[];
  readonly leaving: OffboardingPreview;
  readonly token: string;
  readonly value: string;
  readonly onChange: (userId: string) => void;
}

function ReceiverRow({ row, people, leaving, token, value, onChange }: ReceiverProps) {
  const Icon = ICONS[row.category] ?? IconBox;
  const eligible = people.filter((p) => p.active && p.userId !== leaving.userId);
  const picked = eligible.find((p) => p.userId === value);
  const first = leaving.displayName.split(" ")[0] || leaving.email;
  return (
    <Paper p={12}>
      <Group justify="space-between" wrap="wrap" gap={12}>
        <Group gap={12} wrap="nowrap">
          <ThemeIcon variant="default" size="lg"><Icon size={16} aria-hidden="true" /></ThemeIcon>
          <div>
            <Text size="sm" fw={500}>{CATEGORY_NOUN[row.category] ?? row.category} <Text span ff="monospace">{row.name}</Text></Text>
            {value
              ? <Text size="xs" c="dimmed">{first} is the only owner.</Text>
              : <Group gap={4} wrap="nowrap" c="yellow"><IconAlertCircle size={13} aria-hidden="true" /><Text size="xs">{first} is the only owner. Pick a new owner first.</Text></Group>}
          </div>
        </Group>
        <Stack gap={4} w={200}>
          <AppSelect
            compact
            searchable
            aria-label={`New owner of ${row.name}`}
            placeholder="Pick an owner"
            data={eligible.map((p) => ({ value: p.userId, label: p.displayName || p.subject }))}
            value={value || null}
            onChange={(next) => onChange(next ?? "")}
            leftSection={picked ? <MemberAvatar name={picked.displayName || picked.subject} token={token} size="xs" /> : undefined}
          />
          <Text size="xs" c="dimmed" pl={8}>{picked && value === leaving.managerId ? `${first}'s manager` : `${eligible.length} eligible`}</Text>
        </Stack>
      </Group>
    </Paper>
  );
}

function AccessThatEnds({ preview, at }: { readonly preview: OffboardingPreview; readonly at: string }) {
  const accounts = [
    preview.identityProviderConnected ? "Sign-in account" : "Platform account",
    `${preview.activeSessions} ${preview.activeSessions === 1 ? "session" : "sessions"}`,
    ...(preview.roles ?? []).map((role) => `${role} role`)
  ];
  return (
    <Paper withBorder p={12}>
      <Stack gap={8}>
        <Group justify="space-between"><Text size="sm" fw={500}>Access that ends</Text><Text size="xs" c="dimmed">{at}</Text></Group>
        <Paper p={12}>
          <Stack gap={12}>
            <Stack gap={4}>
              <Group justify="space-between"><Text size="sm" fw={500}>{(preview.groups ?? []).length} shared {(preview.groups ?? []).length === 1 ? "group" : "groups"}</Text><Text size="xs" c="dimmed">Groups stay</Text></Group>
              {(preview.groups ?? []).map((group) => (
                <Group key={group} gap={6} wrap="nowrap"><IconUsersGroup size={13} aria-hidden="true" /><Text size="xs">{group}</Text></Group>
              ))}
              <Text size="xs" c="dimmed">Their access through these ends; nobody else is removed.</Text>
            </Stack>
            <Stack gap={4}>
              <Group justify="space-between"><Text size="sm" fw={500}>Accounts and grants</Text><Text size="xs" c="dimmed">To revoke</Text></Group>
              <SimpleGrid cols={2} spacing={4} verticalSpacing={4}>
                {accounts.map((label) => (
                  <Group key={label} gap={6} wrap="nowrap"><IconApps size={13} aria-hidden="true" /><Text size="xs">{label}</Text></Group>
                ))}
              </SimpleGrid>
              {!preview.identityProviderConnected && <Text size="xs" c="dimmed">No identity provider admin connection, so the sign-in account is not disabled there.</Text>}
            </Stack>
          </Stack>
        </Paper>
      </Stack>
    </Paper>
  );
}

function RecordAlert({ record, busy, onCancel }: { readonly record: Offboarding; readonly busy: boolean; readonly onCancel: (reason: string) => void }) {
  const [reason, setReason] = useState("");
  if (record.status === "PARTIAL_FAILED") {
    return <ProblemAlert problem={{ title: `Stopped at: ${record.failedStep}`, detail: `${record.failure ?? ""} Finish it by offboarding again.`.trim() }} />;
  }
  if (record.status !== "SCHEDULED") return <Alert color="gray">Offboarding {record.status.toLowerCase()} · {when(record.executeAt)}</Alert>;
  return (
    <Alert color="yellow" title={`Scheduled for ${when(record.executeAt)}`}>
      <Group align="flex-end" gap={8} wrap="wrap">
        <AppTextInput label="Reason to cancel" value={reason} onChange={(e) => setReason(e.currentTarget.value)} />
        <AppButton intent="secondary" loading={busy} disabled={!reason.trim()} onClick={() => onCancel(reason)}>Cancel offboarding</AppButton>
      </Group>
    </Alert>
  );
}

interface HandoverProps {
  readonly api: IdentityIntegrationHttpAdapter;
  readonly token: string;
  readonly preview: OffboardingPreview;
  readonly onDone: (notice: { ok: boolean; text: string }) => void;
}

function Handover({ api, token, preview, onDone }: HandoverProps) {
  const people = usePeople(token);
  const rows = ownedRows(preview.categories);
  const [receivers, setReceivers] = useState<Record<string, string>>(() => {
    const saved = preview.offboarding?.transfers ?? [];
    return Object.fromEntries(rows.map((r) => [r.key, saved.find((t) => t.category === r.category && t.assetId === r.assetId)?.receiverId ?? preview.managerId]));
  });
  const [lastDay, setLastDay] = useState("");
  const [mode, setMode] = useState<"NOW" | "SCHEDULED">("SCHEDULED");
  const [busy, setBusy] = useState(false);

  const eligible = new Set(people.filter((p) => p.active && p.userId !== preview.userId).map((p) => p.userId));
  const valid = Object.fromEntries(Object.entries(receivers).filter(([, id]) => eligible.has(id)));
  const open = unassigned(rows, valid);
  const name = preview.displayName || preview.email;
  const scheduled = preview.offboarding?.status === "SCHEDULED";
  const at = mode === "NOW" ? "Now" : lastDay ? `At ${clock(lastDay)}` : "Pick a last day";
  const unrecorded = (preview.categories ?? []).filter((c) => !c.recorded);

  const run = async (action: () => Promise<{ success: boolean; error?: Error }>, done: string) => {
    setBusy(true);
    const res = await action();
    setBusy(false);
    onDone(res.success ? { ok: true, text: done } : { ok: false, text: res.error?.message ?? "Request failed" });
  };
  const submit = () => run(() => api.scheduleOffboarding(token, preview.userId, {
    mode,
    ...(mode === "SCHEDULED" ? { executeAt: new Date(lastDay).toISOString() } : {}),
    transfers: chosenTransfers(rows, valid)
  }), mode === "NOW" ? "Offboarding ran. Check its status below." : "Offboarding scheduled.");

  return (
    <Stack gap={8}>
      <Paper withBorder p={16}>
        <Stack gap={16}>
          <Group justify="space-between" align="flex-start" wrap="wrap" gap={8}>
            <Group gap={12} wrap="nowrap">
              <ThemeIcon variant="default" size="xl"><IconUserMinus size={18} aria-hidden="true" /></ThemeIcon>
              <div>
                <Title order={2} size="h4">Offboard {name}</Title>
                <Text size="sm" c="dimmed">{[preview.title || preview.email, lastDay && `Last day ${when(lastDay)}`].filter(Boolean).join(" · ")}</Text>
              </div>
            </Group>
            <Badge variant="dot" color={open.length ? "yellow" : "green"}>{blockerSummary(open)}</Badge>
          </Group>
          {preview.offboarding && (
            <RecordAlert record={preview.offboarding} busy={busy} onCancel={(reason) => void run(() => api.cancelOffboarding(token, preview.userId, reason, preview.offboarding!.version), "Offboarding cancelled.")} />
          )}
          <Grid gap={12}>
            <Grid.Col span={{ base: 12, md: 9 }}>
              <Paper withBorder p={12}>
                <Stack gap={8}>
                  <Group justify="space-between"><Text size="sm" fw={500}>Hand over</Text><Text size="xs" c="dimmed">{rows.length - open.length} of {rows.length} have a receiver</Text></Group>
                  {rows.map((row) => (
                    <ReceiverRow key={row.key} row={row} people={people} leaving={preview} token={token} value={valid[row.key] ?? ""} onChange={(id) => setReceivers((all) => ({ ...all, [row.key]: id }))} />
                  ))}
                  {!rows.length && <Text size="sm" c="dimmed">Nothing is solely owned by {name}.</Text>}
                  {unrecorded.length > 0 && <Text size="xs" c="dimmed">No owner recorded for {unrecorded.map((c) => c.key).join(", ")}, so they are not checked.</Text>}
                </Stack>
              </Paper>
            </Grid.Col>
            <Grid.Col span={{ base: 12, md: 3 }}>
              <Stack gap={12}>
                <Paper withBorder p={12}>
                  <Stack gap={8}>
                    <Group justify="space-between"><Text size="sm" fw={500}>When</Text>{lastDay && <Text size="xs" c="dimmed">Last day · {new Date(lastDay).toLocaleDateString(undefined, { weekday: "short", month: "short", day: "numeric" })}</Text>}</Group>
                    <Paper p={12}>
                      <Stack gap={8}>
                        <AppTextInput label="Last day and time" type="datetime-local" value={lastDay} onChange={(e) => setLastDay(e.currentTarget.value)} />
                        <AppSegmentedControl fullWidth aria-label="When access ends" value={mode} onChange={(next) => setMode(next as "NOW" | "SCHEDULED")} data={[{ value: "SCHEDULED", label: lastDay ? clock(lastDay) : "Last day" }, { value: "NOW", label: "Now" }]} />
                        <Text size="xs" c="dimmed">{mode === "NOW" ? `${name} loses access as soon as you confirm.` : `${name} keeps access until then, then everything moves at once.`}</Text>
                      </Stack>
                    </Paper>
                  </Stack>
                </Paper>
                <AccessThatEnds preview={preview} at={at} />
              </Stack>
            </Grid.Col>
          </Grid>
        </Stack>
      </Paper>
      <Paper withBorder p={12}>
        <Group justify="space-between" wrap="wrap" gap={8}>
          <Group gap={6} wrap="nowrap" c={open.length ? "yellow" : "dimmed"}>
            <IconAlertCircle size={14} aria-hidden="true" />
            <Text size="sm">{blockerSummary(open)}{open[0] && ` · ${open[0].name} needs a new owner`}</Text>
          </Group>
          <AppButton
            loading={busy}
            disabled={open.length > 0 || scheduled || (mode === "SCHEDULED" && !lastDay)}
            {...(mode === "NOW" ? { intent: "danger" as const, confirmTitle: "Offboard now", confirmMessage: `Remove ${name}'s access now? Owned items move first.`, confirmLabel: "Offboard now" } : {})}
            onClick={() => void submit()}
          >
            {mode === "NOW" ? "Offboard now" : "Schedule offboarding"}
          </AppButton>
        </Group>
      </Paper>
    </Stack>
  );
}

export function OffboardingPanel({ api, token }: { readonly api: IdentityIntegrationHttpAdapter; readonly token: string }) {
  const people = usePeople(token);
  const [userId, setUserId] = useState("");
  const [preview, setPreview] = useState<OffboardingPreview | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    let live = true;
    setPreview(null);
    if (userId) {
      void api.offboardingPreview(token, userId).then((res) => {
        if (!live) return;
        if (res.success) setPreview(res.data);
        else setNotice({ ok: false, text: res.error.message });
      });
    }
    return () => {
      live = false;
    };
  }, [api, token, userId, revision]);

  return (
    <Stack gap={12} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      <AppSelect
        label="Person leaving"
        placeholder="Choose a person"
        searchable
        w={320}
        data={people.map((p) => ({ value: p.userId, label: p.active ? p.displayName || p.subject : `${p.displayName || p.subject} (inactive)` }))}
        value={userId || null}
        onChange={(next) => {
          setNotice(null);
          setUserId(next ?? "");
        }}
      />
      {preview && (
        <Handover
          key={`${preview.userId}:${revision}`}
          api={api}
          token={token}
          preview={preview}
          onDone={(next) => {
            setNotice(next);
            if (next.ok) setRevision((n) => n + 1);
          }}
        />
      )}
    </Stack>
  );
}
