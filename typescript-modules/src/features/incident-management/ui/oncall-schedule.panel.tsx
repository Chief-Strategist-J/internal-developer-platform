/**
 * Blueprint: on-call schedule settings: the tenant's provider, quiet hours, and the native rota.
 * Invariants: nothing is prefilled that the tenant did not save; the PagerDuty token field is write-only.
 */
"use client";

import { useCallback, useEffect, useState } from "react";
import { Alert, Group, Paper, SimpleGrid, Stack, Table } from "@mantine/core";
import { IconCalendar } from "@tabler/icons-react";
import { THEME_STATUS_COLOR } from "../../../shared/theme/theme";
import { FieldProblem } from "../../../shared/errors/problem";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { PeoplePicker, personName, usePeople } from "../../../shared/ui/people";
import { ProblemAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import {
  addShift, getOncallSettings, listShifts, removeShift, saveOncallSettings,
  type OncallProvider, type OncallShift, type SaveOncallSettings, type ShiftRole
} from "../adapter/oncall.adapter";

const PROVIDERS = [{ value: "PAGERDUTY_SYNC", label: "PagerDuty" }, { value: "NATIVE", label: "Platform rota" }];
const ROLES = [{ value: "primary", label: "Primary" }, { value: "secondary", label: "Secondary" }, { value: "lead", label: "Escalation lead" }];
const EMPTY: SaveOncallSettings = { provider: "", quietStart: "", quietEnd: "", timeZone: "", secondaryDelayMinutes: null, pagerDutyPolicyId: "", pagerDutyToken: "", pagerDutyApiUrl: "" };

const asProblem = (e: unknown) => (e instanceof FieldProblem ? e : new FieldProblem(e instanceof Error ? e.message : String(e), {}));

function Refused({ problem }: Readonly<{ problem?: FieldProblem }>) {
  return problem && !Object.keys(problem.fields).length ? <ProblemAlert problem={{ detail: problem.message }} /> : null;
}

function Settings({ token, baseUrl }: Readonly<{ token: string; baseUrl: string }>) {
  const [form, setForm] = useState<SaveOncallSettings>(EMPTY);
  const [version, setVersion] = useState(0);
  const [hasToken, setHasToken] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<FieldProblem>();
  const set = (next: Partial<SaveOncallSettings>) => setForm((f) => ({ ...f, ...next }));
  const apply = useCallback(({ hasPagerDutyToken, version: v, ...saved }: Awaited<ReturnType<typeof getOncallSettings>>) => {
    setForm({ ...saved, pagerDutyToken: "" });
    setVersion(v);
    setHasToken(hasPagerDutyToken);
  }, []);
  useEffect(() => {
    void getOncallSettings(baseUrl, token).then(apply, (e) => setRefused(asProblem(e)));
  }, [baseUrl, token, apply]);
  const save = async () => {
    setBusy(true);
    setRefused(undefined);
    try {
      apply(await saveOncallSettings(baseUrl, token, version, form));
    } catch (e) {
      setRefused(asProblem(e));
    }
    setBusy(false);
  };
  const error = (field: string) => refused?.fields[field];
  return (
    <form onSubmit={(e) => { e.preventDefault(); void save(); }}>
      <Stack gap={10}>
        <Refused problem={refused} />
        <SimpleGrid cols={{ base: 1, sm: 2, md: 4 }} spacing={8}>
          <AppSelect label="Provider" required data={PROVIDERS} value={form.provider || null} error={error("provider")} onChange={(v) => set({ provider: (v ?? "") as OncallProvider | "" })} />
          <AppTextInput label="Quiet hours start" required type="time" value={form.quietStart} error={error("quietStart")} onChange={(e) => set({ quietStart: e.currentTarget.value })} />
          <AppTextInput label="Quiet hours end" required type="time" value={form.quietEnd} error={error("quietEnd")} onChange={(e) => set({ quietEnd: e.currentTarget.value })} />
          <AppTextInput label="Time zone" required description="IANA name, for example Europe/London" value={form.timeZone} error={error("timeZone")} onChange={(e) => set({ timeZone: e.currentTarget.value })} />
          {form.provider === "PAGERDUTY_SYNC" && (
            <>
              <AppTextInput label="Escalation policy ID" required value={form.pagerDutyPolicyId} error={error("pagerDutyPolicyId")} onChange={(e) => set({ pagerDutyPolicyId: e.currentTarget.value })} />
              <AppTextInput label="PagerDuty API address" type="url" description="For accounts outside the default region, for example the EU. Empty uses the platform address." value={form.pagerDutyApiUrl} error={error("pagerDutyApiUrl")} onChange={(e) => set({ pagerDutyApiUrl: e.currentTarget.value })} />
              <AppTextInput label="PagerDuty API token" type="password" autoComplete="off" required={!hasToken} description={hasToken ? "Stored. Leave empty to keep it." : "Read-only REST API key"} value={form.pagerDutyToken} error={error("pagerDutyToken")} onChange={(e) => set({ pagerDutyToken: e.currentTarget.value })} />
            </>
          )}
          {form.provider === "NATIVE" && (
            <AppTextInput label="Secondary delay, minutes" type="number" min={1} value={form.secondaryDelayMinutes ?? ""} error={error("secondaryDelayMinutes")} onChange={(e) => set({ secondaryDelayMinutes: e.currentTarget.value ? Number(e.currentTarget.value) : null })} />
          )}
        </SimpleGrid>
        <Group justify="flex-end"><AppButton type="submit" loading={busy} disabled={!form.provider}>Save on-call settings</AppButton></Group>
      </Stack>
    </form>
  );
}

function Rota({ token, baseUrl }: Readonly<{ token: string; baseUrl: string }>) {
  const people = usePeople(token);
  const [shifts, setShifts] = useState<readonly OncallShift[]>([]);
  const [userId, setUserId] = useState("");
  const [role, setRole] = useState<ShiftRole>("primary");
  const [startsAt, setStartsAt] = useState("");
  const [endsAt, setEndsAt] = useState("");
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<FieldProblem>();
  const load = useCallback(() => listShifts(baseUrl, token).then((rows) => setShifts(Array.isArray(rows) ? rows : []), (e) => setRefused(asProblem(e))), [baseUrl, token]);
  useEffect(() => { void load(); }, [load]);
  // Optimistic: the table changes at once; the reload then confirms it, or restores the server's rows after a refusal.
  const run = async (next: (rows: readonly OncallShift[]) => readonly OncallShift[], action: () => Promise<unknown>) => {
    setBusy(true);
    setRefused(undefined);
    setShifts(next);
    try {
      await action();
    } catch (e) {
      setShifts(shifts);
      setRefused(asProblem(e));
    }
    await load();
    setBusy(false);
  };
  const add = () => {
    const shift = { userId, role, startsAt: new Date(startsAt).toISOString(), endsAt: new Date(endsAt).toISOString() };
    return run((rows) => [...rows, { shiftId: "", ...shift }], () => addShift(baseUrl, token, shift));
  };
  const error = (field: string) => refused?.fields[field];
  return (
    <Stack gap={10}>
      <Refused problem={refused} />
      <form onSubmit={(e) => { e.preventDefault(); void add(); }}>
        <Group gap={8} align="flex-end" wrap="wrap">
          <PeoplePicker token={token} label="Person" required value={userId} onChange={setUserId} error={error("userId")} />
          <AppSelect label="Position" required data={ROLES} value={role} onChange={(v) => v && setRole(v as ShiftRole)} />
          <AppTextInput label="Starts (your time)" required type="datetime-local" value={startsAt} error={error("startsAt")} onChange={(e) => setStartsAt(e.currentTarget.value)} />
          <AppTextInput label="Ends (your time)" required type="datetime-local" value={endsAt} error={error("endsAt")} onChange={(e) => setEndsAt(e.currentTarget.value)} />
          <AppButton type="submit" loading={busy} disabled={!userId || !startsAt || !endsAt}>Add shift</AppButton>
        </Group>
      </form>
      <Table.ScrollContainer minWidth={560}>
        <Table>
          <Table.Thead><Table.Tr><Table.Th>Person</Table.Th><Table.Th>Position</Table.Th><Table.Th>Starts (UTC)</Table.Th><Table.Th>Ends (UTC)</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr></Table.Thead>
          <Table.Tbody>
            {shifts.map((s) => (
              <Table.Tr key={s.shiftId || "pending"}>
                <Table.Td>{personName(people, s.userId)}</Table.Td>
                <Table.Td>{ROLES.find((r) => r.value === s.role)?.label ?? s.role}</Table.Td>
                <Table.Td className="tabular-nums">{s.startsAt.slice(0, 16).replace("T", " ")}</Table.Td>
                <Table.Td className="tabular-nums">{s.endsAt.slice(0, 16).replace("T", " ")}</Table.Td>
                <Table.Td ta="right">
                  <AppButton compact intent="danger" loading={busy} disabled={!s.shiftId} confirmTitle="Remove shift" confirmMessage={`Remove this shift of ${personName(people, s.userId)}?`} confirmLabel="Remove" onClick={() => void run((rows) => rows.filter((r) => r.shiftId !== s.shiftId), () => removeShift(baseUrl, token, s.shiftId))}>Remove</AppButton>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {!shifts.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No current or upcoming shifts.</Alert>}
    </Stack>
  );
}

export function OncallSchedulePanel({ token, baseUrl }: Readonly<{ token: string; baseUrl: string }>) {
  return (
    <Paper withBorder w="100%" p={16}>
      <Stack gap={16}>
        <SectionHeader title="On-call schedule" icon={<IconCalendar size={15} aria-hidden="true" />} />
        <Settings token={token} baseUrl={baseUrl} />
        <Rota token={token} baseUrl={baseUrl} />
      </Stack>
    </Paper>
  );
}
