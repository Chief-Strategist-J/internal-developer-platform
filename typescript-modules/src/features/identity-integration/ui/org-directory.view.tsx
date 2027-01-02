"use client";

import { useCallback, useEffect, useState } from "react";
import { Badge, Group, Paper, Progress, SimpleGrid, Stack, Text, Title, UnstyledButton } from "@mantine/core";
import { IconCopy, IconHierarchy, IconSearch, IconSitemap, IconUsers } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSegmentedControl, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { MemberAvatar } from "../../../shared/ui/member-avatar";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import type { IdentityIntegrationHttpAdapter, MemberProfile, OrgPerson } from "../adapter/identity-integration.adapter";
import { nameOf, orgRows, reportingLine } from "./org-tree";

const NO_TEAM = "No team";
const SHADES = ["gray.2", "gray.4", "gray.5", "gray.6", "gray.7", "dark.3"];

function zoneName(timeZone: string): string {
  return new Intl.DateTimeFormat("en-US", { timeZone, timeZoneName: "shortGeneric" }).formatToParts(new Date()).find((p) => p.type === "timeZoneName")?.value ?? timeZone;
}

const localTime = (timeZone: string) => new Intl.DateTimeFormat(undefined, { timeZone, hour: "numeric", minute: "2-digit" }).format(new Date());

const joined = (on: string) => new Date(`${on}T00:00:00`).toLocaleDateString(undefined, { month: "short", year: "numeric" });

const distinct = (values: readonly string[]) => [...new Set(values.filter(Boolean))].sort((a, b) => a.localeCompare(b));

export function OrgDirectoryPanel({ api, token }: { readonly api: IdentityIntegrationHttpAdapter; readonly token: string }) {
  const [people, setPeople] = useState<readonly OrgPerson[]>([]);
  const [selected, setSelected] = useState("");
  const [search, setSearch] = useState("");
  const [view, setView] = useState("team");
  const [draft, setDraft] = useState<MemberProfile | null>(null);
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);

  const load = useCallback(async () => {
    const res = await api.listOrg(token);
    if (res.success) setPeople(res.data);
    else setNotice({ ok: false, text: res.error.message });
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const avatar = (p: OrgPerson, size?: "sm" | "lg") => (
    <MemberAvatar name={nameOf(p)} token={token} size={size} photoUrl={p.photoUpdatedAt ? api.memberPhotoUrl(p.id, p.photoUpdatedAt) : undefined} />
  );
  const titleOf = (p: OrgPerson) => p.profile.title || (p.roles ?? []).join(", ") || p.email;
  const reportsOf = (id: string) => people.filter((p) => p.profile.managerId === id);
  const top = people.filter((p) => !p.profile.managerId && reportsOf(p.id).length > 0);
  const inColumns = view === "team" ? people.filter((p) => !top.includes(p)) : people;
  const teamOf = (p: OrgPerson) => p.profile.team || NO_TEAM;
  const teams = distinct(people.filter((p) => !top.includes(p)).map(teamOf));
  const zones = distinct(people.map((p) => p.profile.timezone));
  const needle = search.trim().toLowerCase();
  const matches = (p: OrgPerson) => !needle || [nameOf(p), p.email, titleOf(p), p.profile.team, p.profile.location].some((v) => v.toLowerCase().includes(needle));
  const person = people.find((p) => p.id === selected) ?? people[0];
  const segments = [
    ...(top.length ? [{ label: "Leadership", count: top.length }] : []),
    ...teams.map((t) => ({ label: t, count: people.filter((p) => !top.includes(p) && teamOf(p) === t).length }))
  ];

  const row = (p: OrgPerson, depth: number) => (
    <UnstyledButton key={p.id} onClick={() => { setSelected(p.id); setDraft(null); }} aria-pressed={p.id === person?.id}>
      <Paper p={6} pl={6 + depth * 12} bg={p.id === person?.id ? "var(--bg-surface-elevated)" : "transparent"}>
        <Group gap={8} wrap="nowrap">
          {avatar(p, "sm")}
          <div>
            <Text size="sm">{nameOf(p)}</Text>
            <Text size="xs" c="dimmed">{titleOf(p)}</Text>
          </div>
        </Group>
      </Paper>
    </UnstyledButton>
  );

  const save = async () => {
    if (!draft || !person || saving) return;
    setSaving(true);
    const res = await api.saveProfile(token, person.id, draft);
    setSaving(false);
    setNotice(res.success ? { ok: true, text: "Profile saved." } : { ok: false, text: res.error.message });
    if (!res.success) return;
    setDraft(null);
    await load();
  };

  const field = (label: string, key: "title" | "team" | "location" | "joinedOn", type = "text") => (
    <AppTextInput label={label} type={type} value={draft?.[key] ?? ""} onChange={(e) => {
      const value = e.currentTarget.value;
      setDraft((d) => d && { ...d, [key]: value });
    }} />
  );

  const facts = person ? [
    ["Email", person.email],
    ["Local time", person.profile.timezone && localTime(person.profile.timezone)],
    ["Based in", person.profile.location],
    ["Joined", person.profile.joinedOn && joined(person.profile.joinedOn)]
  ] : [];

  return (
    <Paper withBorder w="100%" p={16}>
      <Stack gap={16}>
        {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
        <Group justify="space-between" align="flex-start" wrap="wrap" gap={16}>
          <div>
            <Title order={2} size="h4">Org directory</Title>
            <Text size="sm" c="dimmed">{people.length} people across {top.length ? "leadership and " : ""}{teams.length} teams · {zones.length} time zones</Text>
          </div>
          <Group gap={8} wrap="wrap">
            <AppTextInput aria-label="Name, role, team or city" placeholder="Name, role, team or city" leftSection={<IconSearch size={14} aria-hidden="true" />} value={search} onChange={(e) => setSearch(e.currentTarget.value)} />
            <AppSegmentedControl value={view} onChange={setView} data={[
              { value: "team", label: <Group gap={4} wrap="nowrap"><IconUsers size={14} aria-hidden="true" />By team</Group> },
              { value: "line", label: <Group gap={4} wrap="nowrap"><IconHierarchy size={14} aria-hidden="true" />Reporting line</Group> }
            ]} />
          </Group>
        </Group>

        <Group align="flex-start" gap={16} wrap="wrap">
          <Stack gap={12} style={{ flex: "1 1 480px" }}>
            {view === "team" && (
              <Paper withBorder p={8}>
                <Group gap={24} wrap="wrap">
                  {top.map((p) => row(p, 0))}
                  {top.length > 0 && <Text size="xs" c="dimmed">{top.reduce((n, p) => n + reportsOf(p.id).length, 0)} leads</Text>}
                  <Stack gap={6} style={{ flex: 1 }}>
                    <Progress.Root size="sm" aria-label="People by team">
                      {segments.map((s, i) => <Progress.Section key={s.label} value={(s.count / people.length) * 100} color={SHADES[i % SHADES.length]} />)}
                    </Progress.Root>
                    <Group gap={12}>
                      {segments.map((s) => <Text key={s.label} size="xs" c="dimmed">{s.label} {s.count}</Text>)}
                    </Group>
                  </Stack>
                </Group>
              </Paper>
            )}
            {view === "team" ? (
              <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={12}>
                {teams.map((team) => {
                  const group = inColumns.filter((p) => teamOf(p) === team);
                  const span = distinct(group.map((p) => p.profile.timezone && zoneName(p.profile.timezone)));
                  return (
                    <Stack key={team} gap={2}>
                      <Group justify="space-between" wrap="nowrap">
                        <Text size="sm">{team} <Text span c="dimmed">{group.length}</Text></Text>
                        <Text size="xs" c="dimmed">{span.join(", ")}</Text>
                      </Group>
                      {orgRows(group).filter((r) => matches(r.person)).map((r) => row(r.person, r.depth))}
                    </Stack>
                  );
                })}
              </SimpleGrid>
            ) : (
              <Stack gap={2}>{orgRows(people).filter((r) => matches(r.person)).map((r) => row(r.person, r.depth))}</Stack>
            )}
          </Stack>

          {person && (
            <Paper withBorder p={12} w={260}>
              <Stack gap={12}>
                <Group gap={8} wrap="nowrap">
                  {avatar(person, "lg")}
                  <div>
                    <Group gap={6}>
                      <Text fw={600}>{nameOf(person)}</Text>
                      {person.profile.team && <Badge size="xs" variant="light" color="gray">{person.profile.team}</Badge>}
                    </Group>
                    <Text size="xs" c="dimmed">{titleOf(person)}</Text>
                  </div>
                </Group>
                <Group gap={8} grow>
                  <AppButton compact leftSection={<IconSitemap size={12} aria-hidden="true" />} onClick={() => { setSearch(""); setView("line"); }}>Show in chart</AppButton>
                  <AppButton compact intent="secondary" leftSection={<IconCopy size={12} aria-hidden="true" />} onClick={() => void navigator.clipboard.writeText(person.email).then(() => setNotice({ ok: true, text: "Email copied." }))}>Copy email</AppButton>
                </Group>
                <Stack gap={6}>
                  {facts.map(([label, value]) => (
                    <Group key={label} justify="space-between" wrap="nowrap">
                      <Text size="xs" c="dimmed">{label}</Text>
                      <Text size="xs" truncate>{value || "Not entered"}</Text>
                    </Group>
                  ))}
                </Stack>
                <Stack gap={4}>
                  <Text size="xs" c="dimmed">Reporting line</Text>
                  {reportingLine(people, person.id).map((p) => (
                    <Group key={p.id} gap={6} wrap="nowrap">
                      {avatar(p, "sm")}
                      <Text size="xs">{nameOf(p)}</Text>
                      <Text size="xs" c="dimmed" truncate>{p.id === person.id ? "Viewing" : titleOf(p)}</Text>
                    </Group>
                  ))}
                </Stack>
                <Group justify="space-between" wrap="nowrap">
                  <div>
                    <Text size="xs" c="dimmed">Direct reports</Text>
                    <Text size="sm">{reportsOf(person.id).length} people</Text>
                  </div>
                  <Group gap={0} wrap="nowrap">{reportsOf(person.id).slice(0, 3).map((p) => <span key={p.id}>{avatar(p, "sm")}</span>)}</Group>
                </Group>
                {draft ? (
                  <form onSubmit={(e) => { e.preventDefault(); void save(); }}>
                    <Stack gap={8}>
                      {field("Title", "title")}
                      {field("Team", "team")}
                      <AppSelect label="Manager" clearable data={people.filter((p) => p.id !== person.id).map((p) => ({ value: p.id, label: nameOf(p) }))} value={draft.managerId || null} onChange={(v) => setDraft((d) => d && { ...d, managerId: v ?? "" })} />
                      {field("Based in", "location")}
                      <AppSelect label="Time zone" clearable searchable data={Intl.supportedValuesOf("timeZone")} value={draft.timezone || null} onChange={(v) => setDraft((d) => d && { ...d, timezone: v ?? "" })} />
                      {field("Joined", "joinedOn", "date")}
                      <Group gap={8}>
                        <AppButton type="submit" compact loading={saving}>Save profile</AppButton>
                        <AppButton compact intent="ghost" onClick={() => setDraft(null)}>Cancel</AppButton>
                      </Group>
                    </Stack>
                  </form>
                ) : (
                  <AppButton compact intent="ghost" onClick={() => setDraft(person.profile)}>Edit profile</AppButton>
                )}
              </Stack>
            </Paper>
          )}
        </Group>
      </Stack>
    </Paper>
  );
}
