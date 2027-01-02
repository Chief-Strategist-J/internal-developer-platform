"use client";

import { useState } from "react";
import { Badge, Code, Group, Paper, SimpleGrid, Stack, Tabs, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { Disclosure } from "../../../shared/ui/disclosure";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { ServerDeploymentOpsAdapter } from "../adapter/server-deployment.ops.adapter";
import { adoptFormErrors, type Connection } from "../models/server-deployment.agents.model";
import type { SectionSummary } from "../models/server-deployment.discovery.model";
import type { Server, TestResult } from "../models/server-deployment.model";
import { statusColor } from "./status";
import { useOpsFeedback } from "./use-ops";

/** Connection lifecycle, SSH diagnostics, host-key verification, disconnect, and agent container adoption. */
export function ServerConnectionsPanel({
  ops,
  servers,
  onChanged
}: Readonly<{
  ops: ServerDeploymentOpsAdapter;
  servers: readonly Server[];
  onChanged?: () => void;
}>) {
  const fb = useOpsFeedback();
  const [selectedServerId, setSelectedServerId] = useState("");
  const [connection, setConnection] = useState<Connection | null>(null);
  const [health, setHealth] = useState<TestResult | null>(null);
  const [permissions, setPermissions] = useState<readonly SectionSummary[] | null>(null);
  const [fingerprint, setFingerprint] = useState("");
  const [adoptName, setAdoptName] = useState("");
  const [adoptContainer, setAdoptContainer] = useState("");

  const serverOptions = servers.map((s) => ({ value: s.id, label: `${s.name} (${s.host})` }));
  const adoptErrs = adoptFormErrors({ serverId: selectedServerId, name: adoptName, container: adoptContainer });

  return (
    <Disclosure label="Connections, SSH diagnostics & adopt agent">
      <Paper withBorder p={UI_SPACE.lg}>
        <Stack gap={UI_SPACE.sm}>
          {fb.error && <NoticeAlert notice={{ ok: false, text: fb.error }} onClose={fb.clear} />}
          {fb.notice && <NoticeAlert notice={{ ok: true, text: fb.notice }} onClose={fb.clear} />}
          <AppSelect label="Server / Connection" searchable emptyMessage="Add a server first" data={serverOptions} value={selectedServerId || null} onChange={(v) => { setSelectedServerId(v ?? ""); setConnection(null); setHealth(null); setPermissions(null); }} />
          <Tabs defaultValue="connection">
            <Tabs.List className="portal-tabs-list" mb="md">
              <Tabs.Tab value="connection">Connection</Tabs.Tab>
              <Tabs.Tab value="ssh">SSH tools</Tabs.Tab>
              <Tabs.Tab value="adopt">Adopt agent container</Tabs.Tab>
            </Tabs.List>

            <Tabs.Panel value="connection" pt={UI_SPACE.sm}>
              <Stack gap={UI_SPACE.sm}>
                <Group gap={UI_SPACE.sm} wrap="wrap">
                  <AppButton compact intent="secondary" disabled={!selectedServerId} loading={fb.busy["conn-get"]} onClick={() => void fb.run("conn-get", async () => setConnection(await ops.getConnection(selectedServerId)))}>Get connection</AppButton>
                  <AppButton compact intent="secondary" disabled={!selectedServerId} loading={fb.busy["conn-health"]} onClick={() => void fb.run("conn-health", async () => setHealth(await ops.getConnectionHealth(selectedServerId)))}>Health</AppButton>
                  <AppButton compact intent="secondary" disabled={!selectedServerId} loading={fb.busy["conn-perm"]} onClick={() => void fb.run("conn-perm", async () => setPermissions(await ops.getConnectionPermissions(selectedServerId)))}>Permissions</AppButton>
                  <AppButton compact intent="secondary" disabled={!selectedServerId} loading={fb.busy["conn-recon"]} onClick={() => void fb.run("conn-recon", async () => { setHealth(await ops.reconnectConnection(selectedServerId)); onChanged?.(); }, "Reconnect completed.")}>Reconnect</AppButton>
                  <AppButton compact intent="secondary" disabled={!selectedServerId} loading={fb.busy["disc-val"]} onClick={() => void fb.run("disc-val", async () => setConnection(await ops.validateDisconnectServer(selectedServerId)), "Disconnect preview loaded.")}>Validate disconnect</AppButton>
                  <AppButton compact intent="danger" disabled={!selectedServerId} loading={fb.busy["disc"]} confirmTitle="Disconnect server" confirmLabel="Disconnect" confirmMessage="Revoke SSH access for this server?" onClick={() => void fb.run("disc", async () => { setConnection(await ops.disconnectServer(selectedServerId)); onChanged?.(); }, "Server disconnected.")}>Disconnect</AppButton>
                  <AppButton compact intent="danger" disabled={!selectedServerId} loading={fb.busy["conn-del"]} confirmTitle="Delete connection" confirmLabel="Delete" confirmMessage="Delete and revoke this SSH connection?" onClick={() => void fb.run("conn-del", async () => { setConnection(await ops.deleteConnection(selectedServerId)); onChanged?.(); }, "Connection deleted.")}>Delete connection</AppButton>
                </Group>
                {connection && (
                  <Group gap={UI_SPACE.sm} wrap="wrap">
                    <Badge color={connection.trusted ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.pending}>{connection.trusted ? "Trusted" : "Untrusted"}</Badge>
                    <Text size="sm">{connection.user}@{connection.host}:{connection.port} ({connection.type})</Text>
                    <Code>{connection.fingerprint}</Code>
                  </Group>
                )}
                {health && (
                  <Stack gap={4}>
                    <Badge color={health.ready ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>{health.ready ? "Ready" : "Not ready"}</Badge>
                    {(health.checks ?? []).map((c) => (
                      <Group key={c.name} gap={UI_SPACE.sm}>
                        <Badge color={c.ok ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>{c.name}</Badge>
                        <Text size="sm">{c.detail}</Text>
                      </Group>
                    ))}
                  </Stack>
                )}
                {permissions && permissions.map((p) => (
                  <Group key={p.name} gap={UI_SPACE.sm}>
                    <Badge color={statusColor(p.state)}>{p.state}</Badge>
                    <Text size="sm">{p.name}</Text>
                    <Text size="xs" c="dimmed">{p.count} items</Text>
                  </Group>
                ))}
              </Stack>
            </Tabs.Panel>

            <Tabs.Panel value="ssh" pt={UI_SPACE.sm}>
              <Stack gap={UI_SPACE.sm}>
                <Group gap={UI_SPACE.sm} wrap="wrap">
                  <AppButton compact intent="secondary" disabled={!selectedServerId} loading={fb.busy["ssh-test"]} onClick={() => void fb.run("ssh-test", async () => { setHealth(await ops.testSshConnection({ serverId: selectedServerId })); }, "SSH test completed.")}>Test SSH</AppButton>
                </Group>
                <Group align="flex-end" gap={UI_SPACE.sm} wrap="wrap">
                  <AppTextInput label="Host key fingerprint" placeholder="SHA256:..." value={fingerprint} onChange={(e) => setFingerprint(e.currentTarget.value)} />
                  <AppButton compact disabled={!selectedServerId || !fingerprint.trim()} loading={fb.busy["ssh-hk"]} onClick={() => void fb.run("ssh-hk", async () => { setHealth(await ops.validateSshHostKey({ serverId: selectedServerId, fingerprint: fingerprint.trim() })); onChanged?.(); }, "Host key validated.")}>Validate host key</AppButton>
                </Group>
              </Stack>
            </Tabs.Panel>

            <Tabs.Panel value="adopt" pt={UI_SPACE.sm}>
              <Stack gap={UI_SPACE.sm}>
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <AppTextInput label="Component name" value={adoptName} onChange={(e) => setAdoptName(e.currentTarget.value)} />
                  <AppTextInput label="Existing container name/ID" value={adoptContainer} onChange={(e) => setAdoptContainer(e.currentTarget.value)} />
                </SimpleGrid>
                <Group gap={UI_SPACE.sm} wrap="wrap">
                  <AppButton compact intent="secondary" disabled={Object.keys(adoptErrs).length > 0} loading={fb.busy["adopt-v"]} onClick={() => void fb.run("adopt-v", () => ops.validateAdoptAgent({ serverId: selectedServerId, name: adoptName.trim(), container: adoptContainer.trim() }), "Adopt request is valid.")}>Validate adopt</AppButton>
                  <AppButton compact disabled={Object.keys(adoptErrs).length > 0} loading={fb.busy["adopt"]} onClick={() => void fb.run("adopt", async () => {
                    await ops.adoptAgent({ serverId: selectedServerId, name: adoptName.trim(), container: adoptContainer.trim() });
                    setAdoptName("");
                    setAdoptContainer("");
                  }, "Existing agent container adopted.")}>Adopt agent</AppButton>
                </Group>
              </Stack>
            </Tabs.Panel>
          </Tabs>
        </Stack>
      </Paper>
    </Disclosure>
  );
}
