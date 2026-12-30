"use client";

import { useEffect } from "react";
import { Badge, Group, SimpleGrid, Stack, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import type { ServerDeploymentController } from "../controller/server-deployment.controller";
import { DNS_PROVIDERS } from "../models/server-deployment.model";
import type { ServerDeploymentState } from "../state/server-deployment.state";
import { statusColor } from "./status";

/** Certificate and DNS record of one application hostname. */
export function AppDomain({ state, controller, appId }: Readonly<{ state: ServerDeploymentState; controller: ServerDeploymentController; appId: string }>) {
  const { certificate, dns, connections, form } = state.domain(appId);
  const errors = [`domain:${appId}`, `certificate:${appId}`, `dns:${appId}`].flatMap((scope) => state.errors[scope] ?? []);

  useEffect(() => { void controller.loadDomain(appId); }, [controller, appId]);

  return (
    <Stack gap={UI_SPACE.sm}>
      {errors.map((error) => <NoticeAlert key={error} notice={{ ok: false, text: error }} />)}
      <Group gap={UI_SPACE.sm} wrap="wrap">
        <Text fw={600} size="sm">Certificate</Text>
        {certificate && <Badge color={statusColor(certificate.state)}>{certificate.state}</Badge>}
        {certificate?.expiresAt && <Text size="sm">Expires {new Date(certificate.expiresAt).toLocaleString()}</Text>}
        <AppButton compact intent="secondary" loading={state.busy[`certificate:${appId}`]} confirmTitle="Certificate" confirmLabel="Issue" confirmMessage="Issue or renew the certificate of this hostname?" onClick={() => void controller.issueCertificate(appId)}>Issue or renew certificate</AppButton>
      </Group>
      {certificate?.error && <NoticeAlert notice={{ ok: false, text: certificate.error }} />}
      <Group gap={UI_SPACE.sm} wrap="wrap">
        <Text fw={600} size="sm">DNS record</Text>
        {dns && <Badge color={statusColor(dns.state)}>{dns.state}</Badge>}
        {dns?.value && <Text size="sm">{dns.hostname} {dns.type} {dns.value}</Text>}
        <AppButton compact intent="subtle" loading={state.busy[`domain:${appId}`]} onClick={() => void controller.loadDomain(appId)}>Refresh</AppButton>
      </Group>
      {dns?.detail && <Text size="sm" c="dimmed">{dns.detail}</Text>}
      <form onSubmit={(e) => { e.preventDefault(); void controller.saveDns(appId); }}>
        <Stack gap={UI_SPACE.sm}>
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <AppSelect label="DNS provider" required data={DNS_PROVIDERS} value={form.provider || null} onChange={(v) => controller.editDns(appId, { provider: v ?? "" })} />
            <AppTextInput label="DNS zone" required value={form.zoneRef} onChange={(e) => controller.editDns(appId, { zoneRef: e.currentTarget.value })} />
            <AppSelect label="Cloud connection" required searchable emptyMessage="Add a connection under Connectors" data={connections.map((c) => ({ value: c.connectionId, label: `${c.name} (${c.provider})` }))} value={form.cloudConnectionId || null} onChange={(v) => controller.editDns(appId, { cloudConnectionId: v ?? "" })} />
            <AppNumberInput label="TTL (seconds)" required min={1} allowDecimal={false} value={form.ttl} onChange={(ttl) => controller.editDns(appId, { ttl })} />
          </SimpleGrid>
          <Group justify="flex-end">
            <AppButton type="submit" loading={state.busy[`dns:${appId}`]} disabled={!form.provider || !form.zoneRef.trim() || !form.cloudConnectionId || !(Number(form.ttl) >= 1)}>Save DNS record</AppButton>
          </Group>
        </Stack>
      </form>
    </Stack>
  );
}
