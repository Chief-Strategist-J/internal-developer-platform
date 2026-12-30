"use client";

import { useCallback, useEffect, useState } from "react";
import { Badge, Group, SimpleGrid, Stack, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { ServerDeploymentHttpAdapter } from "../adapter/server-deployment.adapter";
import { DNS_PROVIDERS, PATHS, type Certificate, type CloudConnection, type DnsState } from "../models/server-deployment.model";
import { statusColor } from "./status";

const EMPTY_DNS = { provider: "", zoneRef: "", cloudConnectionId: "", ttl: "" as number | string };

/** Certificate and DNS record of one application hostname. */
export function AppDomain({ api, appId, onChanged }: Readonly<{ api: ServerDeploymentHttpAdapter; appId: string; onChanged: () => void }>) {
  const [certificate, setCertificate] = useState<Certificate | null>(null);
  const [dns, setDns] = useState<DnsState | null>(null);
  const [connections, setConnections] = useState<CloudConnection[]>([]);
  const [form, setForm] = useState(EMPTY_DNS);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const root = `${PATHS.apps}/${encodeURIComponent(appId)}`;

  const act = useCallback(async (key: string, work: () => Promise<unknown>) => {
    setBusy(key);
    setError("");
    try { await work(); } catch (e) { setError((e as Error).message); } finally { setBusy(""); }
  }, []);

  const showDns = useCallback((next: DnsState) => {
    setDns(next);
    setForm((f) => ({ ...f, provider: next.provider ?? f.provider, zoneRef: next.zoneRef ?? f.zoneRef, cloudConnectionId: next.cloudConnectionId ?? f.cloudConnectionId }));
  }, []);

  // Each read fails on its own, so a missing setting of one does not hide the others.
  const load = useCallback(() => act("load", async () => {
    const results = await Promise.allSettled([
      api.read<Certificate>(`${root}/certificate`).then(setCertificate),
      api.read<DnsState>(`${root}/dns`).then(showDns),
      api.list<CloudConnection>(PATHS.connections).then(setConnections)
    ]);
    const failed = results.find((r) => r.status === "rejected");
    if (failed) throw failed.reason;
  }), [act, api, root, showDns]);

  useEffect(() => { void load(); }, [load]);

  return (
    <Stack gap={UI_SPACE.sm}>
      {error && <NoticeAlert notice={{ ok: false, text: error }} />}
      <Group gap={UI_SPACE.sm} wrap="wrap">
        <Text fw={600} size="sm">Certificate</Text>
        {certificate && <Badge color={statusColor(certificate.state)}>{certificate.state}</Badge>}
        {certificate?.expiresAt && <Text size="sm">Expires {new Date(certificate.expiresAt).toLocaleString()}</Text>}
        <AppButton compact intent="secondary" loading={busy === "certificate"} confirmTitle="Certificate" confirmLabel="Issue" confirmMessage="Issue or renew the certificate of this hostname?" onClick={() => void act("certificate", async () => { setCertificate(await api.post<Certificate>(`${root}/certificate`)); onChanged(); })}>Issue or renew certificate</AppButton>
      </Group>
      {certificate?.error && <NoticeAlert notice={{ ok: false, text: certificate.error }} />}
      <Group gap={UI_SPACE.sm} wrap="wrap">
        <Text fw={600} size="sm">DNS record</Text>
        {dns && <Badge color={statusColor(dns.state)}>{dns.state}</Badge>}
        {dns?.value && <Text size="sm">{dns.hostname} {dns.type} {dns.value}</Text>}
        <AppButton compact intent="subtle" loading={busy === "load"} onClick={() => void load()}>Refresh</AppButton>
      </Group>
      {dns?.detail && <Text size="sm" c="dimmed">{dns.detail}</Text>}
      <form onSubmit={(e) => { e.preventDefault(); void act("dns", async () => showDns(await api.post<DnsState>(`${root}/dns`, { ...form, ttl: Number(form.ttl) }))); }}>
        <Stack gap={UI_SPACE.sm}>
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <AppSelect label="DNS provider" required data={DNS_PROVIDERS} value={form.provider || null} onChange={(v) => setForm({ ...form, provider: v ?? "" })} />
            <AppTextInput label="DNS zone" required value={form.zoneRef} onChange={(e) => setForm({ ...form, zoneRef: e.currentTarget.value })} />
            <AppSelect label="Cloud connection" required searchable emptyMessage="Add a connection under Connectors" data={connections.map((c) => ({ value: c.connectionId, label: `${c.name} (${c.provider})` }))} value={form.cloudConnectionId || null} onChange={(v) => setForm({ ...form, cloudConnectionId: v ?? "" })} />
            <AppNumberInput label="TTL (seconds)" required min={1} allowDecimal={false} value={form.ttl} onChange={(ttl) => setForm({ ...form, ttl })} />
          </SimpleGrid>
          <Group justify="flex-end">
            <AppButton type="submit" loading={busy === "dns"} disabled={!form.provider || !form.zoneRef.trim() || !form.cloudConnectionId || !(Number(form.ttl) >= 1)}>Save DNS record</AppButton>
          </Group>
        </Stack>
      </form>
    </Stack>
  );
}
