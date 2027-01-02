"use client";

import { useEffect, useState } from "react";
import { Badge, Box, Group, Modal, Paper, ScrollArea, SimpleGrid, Stack, Text, Title, UnstyledButton } from "@mantine/core";
import { IconArrowRight, IconCheck, IconX } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { PersonAvatar, personName, usePeople } from "../../../shared/ui/people";
import { RoleBasedAccessControlController } from "../controller/role-based-access-control.controller";
import { AccessRequestModel, AccessSettingsModel, RequestStatus, requestHeadline } from "../models/access-request.model";
import { RoleBasedAccessControlState } from "../state/role-based-access-control.state";
import { NoticeAlert } from "../../../shared/ui/problem-alert";

interface PanelProps {
  readonly state: RoleBasedAccessControlState;
  readonly controller: RoleBasedAccessControlController;
}

const TABS = [["PENDING", "Pending", "pending"], ["APPROVED", "Approved", "approved"], ["DECLINED", "Declined", "declined"]] as const;
const SECONDS_PER_HOUR = 3600;

function when(iso: string): string {
  const date = new Date(iso);
  const today = new Date();
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  if (date.toDateString() === today.toDateString()) return date.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });
  if (date.toDateString() === yesterday.toDateString()) return "Yesterday";
  return date.toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

function SeatBar({ used, limit }: { readonly used: number; readonly limit: number }) {
  // One bar per seat; large tenants read the numbers instead.
  if (limit > 60) return null;
  return (
    <Group gap={3} wrap="nowrap" aria-hidden="true">
      {Array.from({ length: limit }, (_, i) => (
        <Box key={i} w={5} h={28} bg={i < used ? "gray.5" : "gray.8"} style={{ borderRadius: 3 }} />
      ))}
    </Group>
  );
}

export function AccessRequests({ state, controller }: PanelProps) {
  const token = state.token ?? "";
  const people = usePeople(token);
  const [status, setStatus] = useState<RequestStatus>("PENDING");
  const [asking, setAsking] = useState(false);
  const [editing, setEditing] = useState(false);

  useEffect(() => {
    void controller.loadAccessRequests(status);
    if (!state.roleMatrix) void controller.loadRoleMatrix();
  }, [controller, state, token, status]);

  const summary = state.accessSummary;
  const seats = state.seats;
  const roles = state.roleMatrix?.roles ?? [];
  const roleName = (name: string) => roles.find((r) => r.name === name)?.displayName || name;
  const sensitiveAreas = (name: string) => {
    const role = roles.find((r) => r.name === name);
    const areas = (state.roleMatrix?.permissions ?? [])
      .filter((p) => p.sensitive && role?.permissions.some((g) => (g.resource === "*" || g.resource === p.resource) && (g.action === "*" || g.action === p.action)))
      .map((p) => p.area);
    return [...new Set(areas)];
  };
  const footer = [
    seats && `${seats.used} of ${seats.limit} seats used`,
    summary && (summary.settings.requestExpiryDays ? `Requests expire after ${summary.settings.requestExpiryDays} days` : "No request expiry set")
  ].filter(Boolean).join(" · ");

  const row = (request: AccessRequestModel) => {
    const own = request.requesterId === state.identity?.subjectId;
    const member = people.some((p) => p.subject === request.requesterId && p.active);
    const areas = sensitiveAreas(request.roleName);
    return (
      <Group key={request.id} component="li" align="flex-start" wrap="nowrap" gap={12}>
        <PersonAvatar people={people} subject={request.requesterId} token={token} size="md" />
        <Box style={{ flex: 1, minWidth: 0 }}>
          <Text size="sm"><Text component="span" inherit fw={600}>{personName(people, request.requesterId)}</Text> <Text component="span" inherit c="dimmed">{requestHeadline(request)}</Text></Text>
          <Group gap={8} mt={4}>
            {request.currentRoles ? (
              <>
                <Text size="xs" c="dimmed" td="line-through">{request.currentRoles.split(", ").map(roleName).join(", ")}</Text>
                <IconArrowRight size={12} aria-label="to" />
              </>
            ) : <Text size="xs" c="dimmed">Join as</Text>}
            <Badge variant="default" tt="none">{roleName(request.roleName)}</Badge>
            {request.durationSeconds && <Text size="xs" c="dimmed">for {request.durationSeconds / SECONDS_PER_HOUR} h</Text>}
            {people.length > 0 && <Text size="xs" c="dimmed">{member ? "No new seat" : "Takes a paid seat"}</Text>}
            {areas.length > 0 && <Badge color="yellow" variant="light" tt="none">{areas.join(" and ")}</Badge>}
          </Group>
          <Text size="sm" c="dimmed" mt={6}>&ldquo;{request.reason}&rdquo;</Text>
          {request.decidedBy && <Text size="xs" c="dimmed" mt={4}>Decided by {personName(people, request.decidedBy)}{request.decisionReason && `: ${request.decisionReason}`}</Text>}
        </Box>
        <Stack gap={8} align="flex-end">
          <Text size="xs" c="dimmed" title={new Date(request.createdAt).toUTCString()}>{when(request.createdAt)}</Text>
          {request.status === "PENDING" && (
            <Group gap={8} wrap="nowrap">
              {own ? (
                <AppButton compact intent="secondary" radius="xl" onClick={() => void controller.decideAccessRequest(request, "cancel", "")}>Cancel request</AppButton>
              ) : summary?.canApprove && (
                <>
                  <AppButton compact intent="secondary" radius="xl" leftSection={<IconX size={13} />} confirmTitle="Decline access request" confirmMessage={`Decline ${personName(people, request.requesterId)}?`} confirmLabel="Decline" onClick={() => void controller.decideAccessRequest(request, "decline", "")}>Decline</AppButton>
                  <AppButton compact intent="secondary" radius="xl" leftSection={<IconCheck size={13} />} onClick={() => void controller.decideAccessRequest(request, "approve", "")}>Approve</AppButton>
                </>
              )}
            </Group>
          )}
        </Stack>
      </Group>
    );
  };

  return (
    <Stack gap={8} w="100%">
      <Paper withBorder p={16} radius="md">
        <Group justify="space-between" align="flex-start">
          <div>
            <Title order={3} size="h4">Access requests</Title>
            <Text size="sm" c="dimmed">People asking to join a project or for a higher role.</Text>
          </div>
          <Group gap={12} wrap="nowrap">
            <div style={{ textAlign: "right" }}>
              <Text size="xl" lh={1} className="tabular-nums">{summary?.pending ?? 0}</Text>
              <Text size="xs" c="dimmed">pending{seats && ` · ${Math.max(seats.limit - seats.used, 0)} seat${seats.limit - seats.used === 1 ? "" : "s"} free`}</Text>
            </div>
            {seats && <SeatBar used={seats.used} limit={seats.limit} />}
          </Group>
        </Group>
        <Group justify="space-between" mt={12}>
          <Group gap={4} role="tablist">
            {TABS.map(([value, label, key]) => (
              <UnstyledButton key={value} role="tab" aria-selected={status === value} onClick={() => setStatus(value)} px={12} py={4} style={{ borderRadius: 999, background: status === value ? "var(--mantine-color-blue-light)" : undefined }}>
                <Text size="sm" c={status === value ? "blue" : undefined} fw={500}>{label} <Text component="span" size="xs" c="dimmed">{summary?.[key] ?? 0}</Text></Text>
              </UnstyledButton>
            ))}
          </Group>
          <Group gap={8}>
            {summary?.canApprove && <AppButton compact intent="ghost" onClick={() => setEditing(true)}>Settings</AppButton>}
            <AppButton compact intent="secondary" radius="xl" onClick={() => setAsking(true)}>Ask for access</AppButton>
          </Group>
        </Group>
        {state.errorMessage && <NoticeAlert notice={{ ok: false, text: state.errorMessage }} />}
        <ScrollArea.Autosize mah={340} mt={12} type="auto">
          {state.accessRequests.length ? (
            <Stack component="ul" gap={20} p={0} pr={12} m={0}>{state.accessRequests.map(row)}</Stack>
          ) : <Text size="sm" c="dimmed">No {status.toLowerCase()} requests.</Text>}
        </ScrollArea.Autosize>
      </Paper>
      <Paper withBorder px={16} py={10} radius="md">
        <Group justify="space-between">
          <Text size="xs" c="dimmed">{footer}</Text>
          <Text size="xs" c="dimmed">Each decision is recorded in the audit trail</Text>
        </Group>
      </Paper>
      <Modal opened={asking} onClose={() => setAsking(false)} title="Ask for access">
        <RequestForm roles={roles.map((r) => ({ value: r.name, label: r.displayName }))} onSubmit={(input) => void controller.fileAccessRequest(input, status).then((ok) => ok && setAsking(false))} error={state.errorMessage} />
      </Modal>
      <Modal opened={editing} onClose={() => setEditing(false)} title="Access settings">
        {summary && <SettingsForm settings={summary.settings} onSubmit={(next) => void controller.saveAccessSettings(next, status).then((ok) => ok && setEditing(false))} error={state.errorMessage} />}
      </Modal>
    </Stack>
  );
}

const numberOrNull = (value: number | string) => (value === "" ? null : Number(value));

function RequestForm({ roles, onSubmit, error }: Readonly<{ roles: { value: string; label: string }[]; onSubmit: (input: { roleName: string; target: string; reason: string; durationSeconds: number | null }) => void; error: string | null }>) {
  const [roleName, setRoleName] = useState("");
  const [target, setTarget] = useState("");
  const [reason, setReason] = useState("");
  const [hours, setHours] = useState<number | string>("");
  return (
    <form onSubmit={(e) => { e.preventDefault(); onSubmit({ roleName, target, reason, durationSeconds: hours === "" ? null : Math.round(Number(hours) * SECONDS_PER_HOUR) }); }}>
      <Stack gap={8}>
        <AppSelect searchable required label="Role" data={roles} value={roleName || null} onChange={(v) => setRoleName(v ?? "")} />
        <AppTextInput label="Project" description="Leave empty for a workspace role" value={target} onChange={(e) => setTarget(e.currentTarget.value)} />
        <AppTextInput required label="Reason" value={reason} onChange={(e) => setReason(e.currentTarget.value)} />
        <AppNumberInput label="Hours" description="Leave empty for standing access" value={hours} onChange={setHours} />
        {error && <NoticeAlert notice={{ ok: false, text: error }} />}
        <Group justify="flex-end"><AppButton type="submit">Send request</AppButton></Group>
      </Stack>
    </form>
  );
}

const SETTINGS = [
  ["requestExpiryDays", "Requests expire after (days)"],
  ["guestMaxLifetimeDays", "Maximum guest lifetime (days)"],
  ["endingSoonDays", "Count a guest as ending soon within (days)"],
  ["undoWindowMinutes", "Undo a batch within (minutes)"]
] as const;

function SettingsForm({ settings, onSubmit, error }: Readonly<{ settings: AccessSettingsModel; onSubmit: (next: AccessSettingsModel) => void; error: string | null }>) {
  const [draft, setDraft] = useState(settings);
  return (
    <form onSubmit={(e) => { e.preventDefault(); onSubmit(draft); }}>
      <Stack gap={8}>
        <SimpleGrid cols={1} spacing={8}>
          {SETTINGS.map(([key, label]) => (
            <AppNumberInput key={key} label={label} value={draft[key] ?? ""} onChange={(v) => setDraft({ ...draft, [key]: numberOrNull(v) })} />
          ))}
        </SimpleGrid>
        {error && <NoticeAlert notice={{ ok: false, text: error }} />}
        <Group justify="flex-end"><AppButton type="submit">Save</AppButton></Group>
      </Stack>
    </form>
  );
}
