"use client";

import { useEffect, useState } from "react";
import { Badge, Checkbox, Group, Paper, SimpleGrid, Stack, Text, ThemeIcon, Title } from "@mantine/core";
import { IconUserCog } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect } from "../../../shared/ui/inputs";
import { personName, usePeople } from "../../../shared/ui/people";
import { RoleBasedAccessControlController } from "../controller/role-based-access-control.controller";
import { GuestGrantModel, cutoffIn, sharedDate } from "../models/access-request.model";
import { RoleBasedAccessControlState } from "../state/role-based-access-control.state";
import { NoticeAlert } from "../../../shared/ui/problem-alert";

const DAY_MS = 86_400_000;
const utc = (iso: string, options: Intl.DateTimeFormatOptions = { weekday: "short", month: "short", day: "numeric", hour: "numeric", minute: "2-digit" }) =>
  new Date(iso).toLocaleString("en-US", { timeZone: "UTC", ...options });

export function GuestExtensions({ state, controller }: { readonly state: RoleBasedAccessControlState; readonly controller: RoleBasedAccessControlController }) {
  const token = state.token ?? "";
  const people = usePeople(token);
  const [namespace, setNamespace] = useState("");
  const [selected, setSelected] = useState<readonly string[]>([]);
  const [days, setDays] = useState<number | string>("");

  const summary = state.accessSummary;
  const canApprove = summary?.canApprove ?? false;
  useEffect(() => {
    if (canApprove) void controller.loadGuests();
  }, [controller, token, canApprove]);
  useEffect(() => {
    void controller.previewExtension(selected, Number(days));
  }, [controller, selected, days]);

  if (!summary || !canApprove) return null;

  const namespaces = [...new Set(state.guests.map((g) => g.targetNamespace))];
  const scope = namespaces.includes(namespace) ? namespace : namespaces[0] ?? "";
  const guests = state.guests.filter((g) => g.targetNamespace === scope);
  const active = guests.filter((g) => g.status === "ACTIVE");
  const picked = selected.filter((id) => active.some((g) => g.id === id));
  const now = Date.now();
  const soonDays = summary.settings.endingSoonDays;
  const soon = soonDays ? active.filter((g) => Date.parse(g.expiresAt) - now <= soonDays * DAY_MS).length : 0;
  const next = active.map((g) => g.expiresAt).sort()[0];
  const preview = picked.length ? state.extensionPreview : null;
  const renewedTo = sharedDate((preview?.items ?? []).flatMap((i) => i.newExpiresAt ?? []));
  const staying = sharedDate(active.filter((g) => !preview?.items.some((i) => i.grantId === g.id && i.outcome === "renewed")).map((g) => g.expiresAt));
  const refused = preview?.items.filter((i) => i.outcome !== "renewed") ?? [];
  const batch = state.lastBatch;
  const canUndo = Boolean(batch?.batchId && batch.undoUntil && Date.parse(batch.undoUntil) > now);

  const row = (guest: GuestGrantModel, index: number) => {
    const live = guest.status === "ACTIVE";
    const name = personName(people, guest.subjectId);
    const label = `G${String(index + 1).padStart(2, "0")} · ${name}`;
    return (
      <Paper key={guest.id} component="label" px={10} py={8} radius="md" bg="var(--bg-surface-elevated)" opacity={live ? 1 : 0.6}>
        <Group justify="space-between" wrap="nowrap" align="flex-start">
          <Checkbox
            size="xs"
            disabled={!live}
            checked={picked.includes(guest.id)}
            onChange={(e) => setSelected(e.currentTarget.checked ? [...picked, guest.id] : picked.filter((id) => id !== guest.id))}
            label={label}
            description={`${guest.subjectId} · ${guest.role}`}
          />
          <Text size="xs" c="dimmed" ta="right">
            {live ? `Ends ${utc(guest.expiresAt)}` : `Revoked ${utc(guest.updatedAt, { month: "short", day: "numeric" })}${guest.revokedBy ? ` by ${personName(people, guest.revokedBy)}` : ""} · can't extend`}
          </Text>
        </Group>
      </Paper>
    );
  };

  const stat = (label: string, value: number) => (
    <Paper px={10} py={8} radius="md" bg="var(--bg-surface-elevated)">
      <Group justify="space-between" wrap="nowrap" align="flex-start">
        <Text size="xs">{label}</Text>
        <Text size="xl" className="tabular-nums">{value}</Text>
      </Group>
    </Paper>
  );

  return (
    <Paper withBorder w="100%" p={16} radius="md">
      <Stack gap={12}>
        <Group justify="space-between" align="flex-start">
          <Group gap={12} wrap="nowrap">
            <ThemeIcon variant="default" size={32} radius="md"><IconUserCog size={18} aria-hidden="true" /></ThemeIcon>
            <div>
              <Title order={3} size="h4">Guest extensions</Title>
              <Text size="sm" c="dimmed">{scope ? `${scope} · temporary guests` : "No temporary guests"}</Text>
            </div>
          </Group>
          <Group gap={8}>
            {namespaces.length > 1 && <AppSelect searchable aria-label="Scope" data={namespaces} value={scope} onChange={(v) => { setNamespace(v ?? ""); setSelected([]); }} allowDeselect={false} />}
            <Badge color="yellow" variant="light" tt="none">{soonDays ? `${soon} ending soon` : `${active.length} active`}</Badge>
          </Group>
        </Group>

        <Paper p={12} radius="md" withBorder>
          <Group justify="space-between" mb={8}>
            <Checkbox
              size="xs"
              label="Select all active guests"
              checked={active.length > 0 && picked.length === active.length}
              indeterminate={picked.length > 0 && picked.length < active.length}
              onChange={() => setSelected(picked.length === active.length ? [] : active.map((g) => g.id))}
            />
            <Group gap={8}>
              <Text size="xs" c="dimmed" className="tabular-nums">{picked.length} of {active.length} selected ·</Text>
              <AppNumberInput aria-label="Days to add" placeholder="Days" w={90} value={days} onChange={setDays} />
            </Group>
          </Group>
          <SimpleGrid cols={{ base: 1, md: 2 }} spacing={8} verticalSpacing={8}>{guests.map(row)}</SimpleGrid>
        </Paper>

        <Paper p={12} radius="md" withBorder>
          <Group justify="space-between" mb={8}>
            <Text size="sm" fw={500}>If you save</Text>
            <Text size="xs" c="dimmed">UTC</Text>
          </Group>
          <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={8}>
            {stat(renewedTo ? `Renewed to ${utc(renewedTo)}` : "Renewed", preview?.renewed ?? 0)}
            {stat(staying ? `Still ending ${utc(staying)}` : "Still ending", preview?.stillEnding ?? active.length)}
            {stat("Revoked, never reactivated", guests.length - active.length)}
          </SimpleGrid>
          {refused.length > 0 && <Text size="xs" c="yellow" mt={8}>Not extended: {refused.map((i) => `${personName(people, guests.find((g) => g.id === i.grantId)?.subjectId ?? i.grantId)} (${i.outcome.replaceAll("_", " ")})`).join(", ")}</Text>}
          {state.errorMessage && <NoticeAlert notice={{ ok: false, text: state.errorMessage }} />}
          <Group justify="space-between" mt={12}>
            <Text size="xs" c="dimmed"><Text component="span" inherit fw={600}>Now</Text> {utc(new Date(now).toISOString())}{next && ` · ${cutoffIn(next, now)}`}</Text>
            <Group gap={8}>
              <AppButton compact intent="ghost" disabled={!canUndo} onClick={() => void controller.undoExtension(batch?.batchId ?? "")}>Undo batch</AppButton>
              <AppButton compact intent="ghost" color="red" disabled={!picked.length} confirmTitle="Revoke guest access" confirmMessage={`Revoke ${picked.length} grant(s)? A revoked grant is never reactivated.`} confirmLabel="Revoke" onClick={() => void controller.changeGuests("bulk-revoke", picked, 0).then(() => setSelected([]))}>Revoke</AppButton>
              <AppButton compact disabled={!preview?.renewed} onClick={() => void controller.changeGuests("bulk-extend", picked, Number(days)).then(() => setSelected([]))}>Save</AppButton>
            </Group>
          </Group>
        </Paper>
      </Stack>
    </Paper>
  );
}
