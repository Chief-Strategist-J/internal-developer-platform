/**
 * Blueprint: the tenant's own telemetry server addresses and automatic health-check timings.
 * Invariants: no value is pre-filled; only what the tenant saved is shown.
 */
"use client";

import { useCallback, useEffect, useState } from "react";
import { Group, NumberInput, Stack, Text, TextInput } from "@mantine/core";
import { FieldProblem } from "../../../shared/errors/problem";
import { AppButton } from "../../../shared/ui/action-button";
import { ProblemAlert } from "../../../shared/ui/problem-alert";
import { getTenantSettings, saveTenantSettings, type TenantSettings } from "../adapter/tenant-settings.adapter";
import { TableSkeleton } from "../../../shared/ui/shimmer";

interface Field {
  readonly key: string;
  readonly label: string;
}

const ADDRESS_FIELDS: readonly Field[] = [
  { key: "lokiUrl", label: "Loki address" },
  { key: "tempoUrl", label: "Tempo address" },
  { key: "prometheusUrl", label: "Prometheus address" },
];

const CHECK_FIELDS: readonly Field[] = [
  { key: "periodSeconds", label: "Seconds between checks" },
  { key: "timeoutSeconds", label: "Check timeout in seconds" },
  { key: "failureThreshold", label: "Failures before unhealthy" },
  { key: "successThreshold", label: "Successes before healthy" },
  { key: "tcpPort", label: "Server port to check" },
];

type Props = Readonly<{ token: string; baseUrl: string }>;

function SettingsForm({ token, baseUrl, path, title, hint, fields, numeric }: Props & Readonly<{ path: string; title: string; hint: string; fields: readonly Field[]; numeric?: boolean }>) {
  const [values, setValues] = useState<TenantSettings>();
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState(false);
  const [refused, setRefused] = useState<FieldProblem>();
  const refuse = (e: unknown) => setRefused(e instanceof FieldProblem ? e : new FieldProblem(e instanceof Error ? e.message : String(e), {}));
  const load = useCallback(() => {
    setRefused(undefined);
    getTenantSettings(baseUrl, token, path).then(setValues, refuse);
  }, [baseUrl, token, path]);
  useEffect(load, [load]);
  const change = (key: string, value: string | number | null) => {
    setSaved(false);
    setValues((v) => v && { ...v, [key]: value });
  };
  const save = async () => {
    if (!values) return;
    setBusy(true);
    setRefused(undefined);
    try {
      setValues(await saveTenantSettings(baseUrl, token, path, values));
      setSaved(true);
    } catch (e) {
      refuse(e);
    }
    setBusy(false);
  };
  const general = refused && !fields.some((f) => refused.fields[f.key]);
  return (
    <form onSubmit={(e) => { e.preventDefault(); void save(); }}>
      <Stack gap={8}>
        <Text fw={600} size="sm">{title}</Text>
        <Text size="xs" c="dimmed">{hint}</Text>
        {!values && !refused && <TableSkeleton rows={3} columns={3} />}
        {values && fields.map((f) => numeric ? (
          <NumberInput key={f.key} label={f.label} required allowDecimal={false} min={1} placeholder="Not set" value={values[f.key] || ""} error={refused?.fields[f.key]}
            onChange={(v) => change(f.key, typeof v === "number" ? v : null)} />
        ) : (
          <TextInput key={f.key} label={f.label} type="url" placeholder="Not set" value={values[f.key] ?? ""} error={refused?.fields[f.key]}
            onChange={(e) => change(f.key, e.currentTarget.value || null)} />
        ))}
        {general && <ProblemAlert problem={{ detail: refused.message }} />}
        <Group justify="flex-end" gap={8}>
          {saved && <Text size="xs" c="dimmed" role="status">Saved</Text>}
          {!values && refused && <AppButton compact intent="secondary" onClick={load}>Retry</AppButton>}
          <AppButton compact type="submit" loading={busy} disabled={!values}>Save</AppButton>
        </Group>
      </Stack>
    </form>
  );
}

export function TenantSettingsForms(props: Props) {
  return (
    <Stack gap={16} mt={16}>
      <SettingsForm {...props} path="telemetry-addresses" title="Telemetry servers" fields={ADDRESS_FIELDS}
        hint="Your own Loki, Tempo and Prometheus. Use https on a public address; private addresses work only if your platform operator has allowed their range." />
      <SettingsForm {...props} path="check-defaults" title="Automatic server health checks" fields={CHECK_FIELDS} numeric
        hint="A health check is created for each connected server once all of these are saved." />
    </Stack>
  );
}
