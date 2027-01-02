"use client";

import { useCallback, useDeferredValue, useEffect, useState } from "react";
import { Alert, Badge, FileButton, Group, Paper, Progress, SimpleGrid, Stack, Table, Text, Title, UnstyledButton, VisuallyHidden } from "@mantine/core";
import { IconRefresh, IconSearch, IconTrash, IconUserPlus, IconX } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { MemberAvatar } from "../../../shared/ui/member-avatar";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import type { AdminConnection, IdentityIntegrationHttpAdapter, Invite, Member, MemberFilter, MemberSummary } from "../adapter/identity-integration.adapter";
import { AdminConnectionForm } from "./admin-connection.form";

const STATUS = {
  ACTIVE: { label: "Active", color: "green" },
  PENDING_APPROVAL: { label: "Pending", color: "yellow" },
  SUSPENDED: { label: "Inactive", color: "gray" }
} as const;

const TIME_UNITS: ReadonlyArray<readonly [Intl.RelativeTimeFormatUnit, number]> = [["day", 86_400_000], ["hour", 3_600_000], ["minute", 60_000]];

function lastActive(at?: string): string {
  if (!at) return "Never";
  const elapsed = new Date(at).getTime() - Date.now();
  const [unit, ms] = TIME_UNITS.find(([, size]) => Math.abs(elapsed) >= size) ?? ["minute", 60_000];
  return new Intl.RelativeTimeFormat(undefined, { numeric: "auto" }).format(Math.round(elapsed / ms), unit);
}

const shortDate = (at: string) => new Date(at).toLocaleDateString(undefined, { month: "short", day: "numeric" });

function toBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).split(",")[1] ?? "");
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
}

function FilterCard({ label, count, total, active, onClick }: { label: string; count: number; total: number; active: boolean; onClick: () => void }) {
  return (
    <UnstyledButton onClick={onClick} aria-pressed={active}>
      <Paper withBorder p={8} bg={active ? "var(--bg-surface-elevated)" : undefined}>
        <Group justify="space-between" wrap="nowrap" gap={8}>
          <Text size="xs" c="dimmed" tt="capitalize" truncate>{label}</Text>
          <Text size="sm" className="tabular-nums">{count}</Text>
        </Group>
        <Progress size="xs" color="gray" value={total ? (count / total) * 100 : 0} aria-hidden="true" />
      </Paper>
    </UnstyledButton>
  );
}

export function MembersPanel({ api, token }: { readonly api: IdentityIntegrationHttpAdapter; readonly token: string }) {
  const [members, setMembers] = useState<readonly Member[]>([]);
  const [summary, setSummary] = useState<MemberSummary | null>(null);
  const [filter, setFilter] = useState<MemberFilter>({});
  const [search, setSearch] = useState("");
  const query = useDeferredValue(search);
  const [seatLimit, setSeatLimit] = useState<number | string>("");
  const [maxPhotoBytes, setMaxPhotoBytes] = useState<number | string>("");
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [revision, setRevision] = useState(0);
  const [connection, setConnection] = useState<AdminConnection | null>(null);
  const [invites, setInvites] = useState<readonly Invite[]>([]);
  const [roles, setRoles] = useState<string[]>([]);
  const [invitedOnly, setInvitedOnly] = useState(false);
  const [inviting, setInviting] = useState(false);
  const [email, setEmail] = useState("");
  const [inviteRole, setInviteRole] = useState("");

  useEffect(() => {
    let live = true;
    void Promise.all([api.adminConnection(token), api.listInvites(token), api.listGroupMappings(token)]).then(([conn, inv, maps]) => {
      if (!live) return;
      if (conn.success) setConnection(conn.data);
      if (inv.success) setInvites(inv.data);
      if (maps.success) setRoles([...new Set(maps.data.filter((m) => m.status === "APPROVED").map((m) => m.roleName))]);
    });
    return () => {
      live = false;
    };
  }, [api, token, revision]);

  const loadSummary = useCallback(async () => {
    const res = await api.memberSummary(token);
    if (!res.success) return setNotice({ ok: false, text: res.error.message });
    setSummary(res.data);
    setSeatLimit(res.data.settings.seatLimit ?? "");
    setMaxPhotoBytes(res.data.settings.maxPhotoBytes ?? "");
  }, [api, token]);

  useEffect(() => {
    void loadSummary();
  }, [loadSummary, revision]);

  useEffect(() => {
    let live = true;
    void api.listMembers(token, { ...filter, q: query }).then((res) => {
      if (!live) return;
      if (res.success) setMembers(res.data);
      else setNotice({ ok: false, text: res.error.message });
    });
    return () => {
      live = false;
    };
  }, [api, token, filter, query, revision]);

  const run = async (action: () => Promise<{ success: boolean; error?: Error }>, done: string) => {
    setBusy(true);
    const res = await action();
    setBusy(false);
    setNotice(res.success ? { ok: true, text: done } : { ok: false, text: res.error?.message ?? "Request failed" });
    if (res.success) setRevision((n) => n + 1);
    return res.success;
  };

  const self = members.find((m) => m.self);
  const total = summary?.total ?? 0;
  const seats = summary?.settings.seatLimit;
  const optional = (v: number | string) => (typeof v === "number" ? v : null);
  const used = (summary?.active ?? 0) + (summary?.invited ?? 0);
  const configured = connection?.configured ?? false;
  const blocked = !configured
    ? "Inviting people and changing roles need the Keycloak admin connection. An admin enters it below."
    : roles.length === 0
      ? "Add and approve a group to role mapping under Issuers & Mappings to choose roles."
      : "";
  const needle = query.trim().toLowerCase();
  const shownMembers = invitedOnly ? [] : members;
  const shownInvites = filter.status ? [] : invites.filter((i) => (!filter.role || i.role === filter.role) && i.email.includes(needle));
  const pick = (next: MemberFilter) => {
    setInvitedOnly(false);
    setFilter(next);
  };
  const roleSelect = (label: string, current: string, save: (role: string) => Promise<{ success: boolean; error?: Error }>) => (
    <AppSelect compact w={160} aria-label={label} placeholder="No role" data={[...new Set([...roles, ...(current ? [current] : [])])]} value={current || null} disabled={Boolean(blocked) || busy} title={blocked || undefined} onChange={(role) => role && role !== current && void run(() => save(role), "Role changed.")} />
  );

  return (
    <Paper withBorder w="100%" p={16}>
      <Stack gap={16}>
        {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}

        <Group justify="space-between" align="flex-start" wrap="wrap" gap={16}>
          <div>
            <Title order={2} size="h4">Members</Title>
            <Text size="sm" c="dimmed">Everyone in your workspace.</Text>
          </div>
          <Group gap={16} wrap="wrap">
            {summary && (seats ? (
              <Stack gap={4} miw={140}>
                <Group justify="space-between" gap={16}>
                  <Text size="xs" className="tabular-nums">{used} of {seats} seats</Text>
                  <Text size="xs" c="dimmed" className="tabular-nums">{Math.max(seats - used, 0)} free</Text>
                </Group>
                <Progress.Root size="sm" aria-label="Seats used">
                  <Progress.Section value={Math.min((summary.active / seats) * 100, 100)} />
                  <Progress.Section value={Math.min((summary.invited / seats) * 100, 100)} color="gray" />
                </Progress.Root>
              </Stack>
            ) : <Text size="xs" c="dimmed">No seat limit set</Text>)}
            <AppButton disabled={Boolean(blocked)} aria-expanded={inviting} leftSection={<IconUserPlus size={14} aria-hidden="true" />} onClick={() => setInviting((open) => !open)}>Invite people</AppButton>
          </Group>
        </Group>

        {blocked && <Text size="xs" c="dimmed">{blocked}</Text>}

        {inviting && !blocked && (
          <form onSubmit={(e) => {
            e.preventDefault();
            void run(() => api.invite(token, email, inviteRole), "Invite sent.").then((sent) => sent && setEmail(""));
          }}>
            <Group align="flex-end" gap={8} wrap="wrap">
              <AppTextInput label="Email" type="email" required value={email} onChange={(e) => setEmail(e.currentTarget.value)} />
              <AppSelect label="Role" required data={roles} value={inviteRole || null} onChange={(role) => setInviteRole(role ?? "")} />
              <AppButton type="submit" loading={busy} disabled={!email || !inviteRole}>Send invite</AppButton>
            </Group>
          </form>
        )}

        <Group gap={8} wrap="wrap">
          <MemberAvatar name={self?.displayName || self?.email || "You"} token={token} photoUrl={self?.photoUpdatedAt ? api.ownPhotoUrl(self.photoUpdatedAt) : undefined} />
          <FileButton accept="image/png,image/jpeg,image/webp" onChange={(file) => file && void run(async () => api.saveOwnPhoto(token, await toBase64(file)), "Photo saved.")}>
            {(props) => <AppButton {...props} intent="secondary" compact loading={busy}>{self?.photoUpdatedAt ? "Replace my photo" : "Upload my photo"}</AppButton>}
          </FileButton>
          {self?.photoUpdatedAt && <AppButton intent="ghost" compact loading={busy} onClick={() => void run(() => api.removeOwnPhoto(token), "Photo removed.")}>Remove my photo</AppButton>}
        </Group>

        <SimpleGrid cols={{ base: 2, md: 6 }} spacing={8} verticalSpacing={8}>
          <FilterCard label="Everyone" count={total} total={total} active={!invitedOnly && !filter.role && !filter.status} onClick={() => pick({})} />
          {summary?.roles.map((r) => (
            <FilterCard key={r.role} label={r.role} count={r.count} total={total} active={filter.role === r.role} onClick={() => pick({ role: r.role })} />
          ))}
          <FilterCard label="Pending" count={summary?.pending ?? 0} total={total} active={filter.status === "PENDING_APPROVAL"} onClick={() => pick({ status: "PENDING_APPROVAL" })} />
          <FilterCard label="Invited" count={summary?.invited ?? 0} total={total} active={invitedOnly} onClick={() => { setFilter({}); setInvitedOnly(true); }} />
        </SimpleGrid>

        <AppTextInput clearable aria-label="Search name or email" placeholder="Search name or email" leftSection={<IconSearch size={14} aria-hidden="true" />} value={search} onChange={(e) => setSearch(e.currentTarget.value)} />

        <Table.ScrollContainer minWidth={680}>
          <Table>
            <Table.Thead><Table.Tr><Table.Th>Member</Table.Th><Table.Th>Role</Table.Th><Table.Th>Last active</Table.Th><Table.Th>Status</Table.Th><Table.Th ta="right"><VisuallyHidden>Actions</VisuallyHidden></Table.Th></Table.Tr></Table.Thead>
            <Table.Tbody>
              {shownMembers.map((m) => {
                const name = m.displayName || m.subject;
                return (
                  <Table.Tr key={m.id}>
                    <Table.Td>
                      <Group gap={8} wrap="nowrap">
                        <MemberAvatar name={name} token={token} photoUrl={m.photoUpdatedAt ? api.memberPhotoUrl(m.id, m.photoUpdatedAt) : undefined} />
                        <div>
                          <Group gap={8} wrap="nowrap"><Text size="sm">{name}</Text>{m.self && <Badge size="xs" variant="light" color="gray">You</Badge>}</Group>
                          <Text size="xs" c="dimmed">{m.email}</Text>
                        </div>
                      </Group>
                    </Table.Td>
                    <Table.Td>
                      {m.self || m.status !== "ACTIVE" || (m.roles ?? []).length > 1
                        ? <Text size="sm" c="dimmed">{(m.roles ?? []).join(", ") || "No role"}</Text>
                        : roleSelect(`Role of ${name}`, m.roles[0] ?? "", (role) => api.changeMemberRole(token, m.id, role, m.version))}
                    </Table.Td>
                    <Table.Td title={m.lastActiveAt && new Date(m.lastActiveAt).toLocaleString()}>{lastActive(m.lastActiveAt)}</Table.Td>
                    <Table.Td><Badge size="xs" variant="dot" color={STATUS[m.status].color}>{STATUS[m.status].label}</Badge></Table.Td>
                    <Table.Td ta="right">
                      <Group gap={8} justify="flex-end" wrap="nowrap">
                        {m.status === "PENDING_APPROVAL" && <AppButton compact intent="secondary" loading={busy} onClick={() => void run(() => api.approveUser(token, m.id, m.version), "Member approved.")}>Approve</AppButton>}
                        {!m.self && m.status !== "SUSPENDED" && (
                          <AppButton compact intent="danger" loading={busy} aria-label={`Remove ${name}`} confirmTitle="Remove member" confirmMessage={`Remove ${name}? Their access is suspended and their sessions are signed out.`} confirmLabel="Remove member" onClick={() => void run(() => api.removeMember(token, m.id, m.version), "Member removed.")}>
                            <IconTrash size={14} aria-hidden="true" />
                          </AppButton>
                        )}
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                );
              })}
              {shownInvites.map((i) => (
                <Table.Tr key={i.id}>
                  <Table.Td>
                    <Group gap={8} wrap="nowrap">
                      <MemberAvatar name={i.email} token={token} />
                      <div>
                        <Text size="sm" c="dimmed">{i.email}</Text>
                        <Text size="xs" c="dimmed">Invited {shortDate(i.invitedAt)} by {i.invitedByName}</Text>
                      </div>
                    </Group>
                  </Table.Td>
                  <Table.Td>{roleSelect(`Role of ${i.email}`, i.role, (role) => api.changeInviteRole(token, i.id, role))}</Table.Td>
                  <Table.Td>{i.expiresAt ? `Expires ${shortDate(i.expiresAt)}` : ""}</Table.Td>
                  <Table.Td><Badge size="xs" variant="dot" color="yellow">Invited</Badge></Table.Td>
                  <Table.Td ta="right">
                    <Group gap={8} justify="flex-end" wrap="nowrap">
                      <AppButton compact intent="secondary" disabled={!configured} loading={busy} leftSection={<IconRefresh size={12} aria-hidden="true" />} onClick={() => void run(() => api.resendInvite(token, i.id), "Invite sent again.")}>Resend</AppButton>
                      <AppButton compact intent="danger" disabled={!configured} loading={busy} aria-label={`Revoke invite for ${i.email}`} confirmTitle="Revoke invite" confirmMessage={`Revoke the invite for ${i.email}? The account created for it is deleted and the seat is freed.`} confirmLabel="Revoke invite" onClick={() => void run(() => api.revokeInvite(token, i.id), "Invite revoked.")}>
                        <IconX size={14} aria-hidden="true" />
                      </AppButton>
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        {!shownMembers.length && !shownInvites.length && <Alert variant="light" color="gray">No members match.</Alert>}
        <Group justify="space-between" gap={8} wrap="wrap">
          <Text size="xs" c="dimmed" className="tabular-nums">Showing {shownMembers.length + shownInvites.length} of {total + invites.length}</Text>
          <Text size="xs" c="dimmed">Role changes save right away and sign the member out.</Text>
        </Group>

        {connection && <AdminConnectionForm key={connection.version} connection={connection} busy={busy} onSave={(input) => void run(() => api.saveAdminConnection(token, input), "Connection saved.")} />}

        {summary && (
          <form onSubmit={(e) => {
            e.preventDefault();
            void run(() => api.saveMemberSettings(token, { seatLimit: optional(seatLimit), maxPhotoBytes: optional(maxPhotoBytes), version: summary.settings.version }), "Member settings saved.");
          }}>
            <Group align="flex-end" gap={8} wrap="wrap">
              <AppNumberInput label="Seat limit" description="Most active members allowed; empty means not set" min={1} allowDecimal={false} value={seatLimit} onChange={setSeatLimit} />
              <AppNumberInput label="Maximum photo size (bytes)" description="Uploads stay disabled until an admin sets this" min={1} allowDecimal={false} value={maxPhotoBytes} onChange={setMaxPhotoBytes} />
              <AppButton type="submit" intent="secondary" loading={busy}>Save settings</AppButton>
            </Group>
          </form>
        )}
      </Stack>
    </Paper>
  );
}
