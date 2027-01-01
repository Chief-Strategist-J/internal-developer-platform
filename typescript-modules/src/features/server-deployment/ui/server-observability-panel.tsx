"use client";

import { useEffect, useState } from "react";
import { Checkbox, Group, Stack, Tabs, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { RUNTIME_LABELS, TRUNCATED } from "../models/server-deployment.model";
import { AgentsCollectorsPanel } from "./agents-collectors-panel";
import { JobsAuditPanel } from "./jobs-audit-panel";
import { MonitoringPanel } from "./monitoring-panel";
import { ServerApplicationsPanel } from "./server-applications-panel";
import { useServerDeployment } from "./server-connections";
import { ServerDiscoveryPanel } from "./server-discovery-panel";
import { ServerLogs } from "./server-logs";
import { useOpsAdapter } from "./use-ops";

/** Server discovery, detected apps, host monitoring plans, SSH-copied server logs, agents/collectors, and operational jobs/audit. */
export function ServerObservabilityPanel({ token, baseUrl, onSignIn }: Readonly<{ token: string; baseUrl: string; onSignIn: () => void }>) {
  const { state, controller } = useServerDeployment(baseUrl, token);
  const ops = useOpsAdapter(baseUrl, token);
  const { servers } = state;
  const [selectedServerId, setSelectedServerId] = useState("");
  const [activeTab, setActiveTab] = useState("discovery");

  useEffect(() => {
    if (token) void controller.loadServers();
  }, [token, controller]);

  const trustedServers = servers.filter((s) => s.trusted);
  const activeServer = trustedServers.find((s) => s.id === selectedServerId) ?? trustedServers[0];
  const serverOptions = trustedServers.map((s) => ({
    value: s.id,
    label: `${s.name} (${s.host})${s.kubernetes ? `, ${RUNTIME_LABELS.kubernetes}` : ""}`
  }));

  useEffect(() => {
    if (token && activeTab === "logs" && activeServer?.id) {
      void controller.readLogs(activeServer.id);
    }
  }, [token, activeTab, activeServer?.id, controller]);

  if (!token) return <SignInRequired title="Server observability" onSignIn={onSignIn} />;

  return (
    <Tabs value={activeTab} onChange={(v) => v && setActiveTab(v)}>
      <Tabs.List className="portal-tabs-list" mb={UI_SPACE.lg}>
        <Tabs.Tab value="discovery">Discovery &amp; Apps</Tabs.Tab>
        <Tabs.Tab value="monitoring">Host monitoring plans</Tabs.Tab>
        <Tabs.Tab value="logs">Server logs</Tabs.Tab>
        <Tabs.Tab value="agents">Agents &amp; Collectors</Tabs.Tab>
        <Tabs.Tab value="jobs">Jobs &amp; Audit</Tabs.Tab>
      </Tabs.List>

      <Tabs.Panel value="discovery">
        <Stack gap={UI_SPACE.lg}>
          <SectionHeader
            title="Discovery &amp; Apps"
            subtitle="Inspect server inventory, runtimes, activity, detected applications, and health checks."
            actions={<AppButton intent="secondary" loading={state.busy["servers"]} onClick={() => void controller.loadServers()}>Refresh</AppButton>}
          />
          {state.errors["servers"] && <NoticeAlert notice={{ ok: false, text: state.errors["servers"] }} onClose={() => controller.dismiss("servers")} />}
          {state.serversTruncated && <Text size="sm" c="dimmed">{TRUNCATED}</Text>}
          {!state.busy["servers"] && trustedServers.length === 0 ? (
            <NoticeAlert notice={{ ok: true, severity: "info", text: "No trusted SSH server yet. Add a server and confirm its fingerprint under Connectors → SSH servers." }} />
          ) : (
            <AppSelect
              label="Server"
              searchable
              emptyMessage="Add and trust a server under Connectors → SSH servers"
              data={serverOptions}
              value={activeServer?.id ?? null}
              onChange={(v) => setSelectedServerId(v ?? "")}
            />
          )}
          {activeServer && (
            <>
              <ServerDiscoveryPanel ops={ops} serverId={activeServer.id} serverName={activeServer.name} />
              <ServerApplicationsPanel key={activeServer.id} ops={ops} serverId={activeServer.id} />
            </>
          )}
        </Stack>
      </Tabs.Panel>

      <Tabs.Panel value="monitoring">
        <MonitoringPanel ops={ops} servers={servers} />
      </Tabs.Panel>

      <Tabs.Panel value="logs">
        <Stack gap={UI_SPACE.lg}>
          <SectionHeader
            title="Server logs"
            subtitle="Read SSH-copied container logs from trusted servers without installing an agent."
            actions={<AppButton intent="secondary" loading={state.busy["servers"]} onClick={() => void controller.loadServers()}>Refresh</AppButton>}
          />
          {state.errors["servers"] && <NoticeAlert notice={{ ok: false, text: state.errors["servers"] }} onClose={() => controller.dismiss("servers")} />}
          {state.serversTruncated && <Text size="sm" c="dimmed">{TRUNCATED}</Text>}
          {!state.busy["servers"] && trustedServers.length === 0 ? (
            <NoticeAlert notice={{ ok: true, severity: "info", text: "No trusted SSH server yet. Add a server and confirm its fingerprint under Connectors → SSH servers." }} />
          ) : (
            <AppSelect
              label="Server"
              searchable
              emptyMessage="Add and trust a server under Connectors → SSH servers"
              data={serverOptions}
              value={activeServer?.id ?? null}
              onChange={(v) => setSelectedServerId(v ?? "")}
            />
          )}
          {activeServer && (
            <>
              <Group gap={UI_SPACE.sm} wrap="wrap">
                <Checkbox
                  label="Collect logs"
                  description="Copied over SSH; nothing is installed on the server."
                  disabled={state.busy[activeServer.id]}
                  checked={Boolean(activeServer.collectLogs)}
                  onChange={(e) => void controller.setCollectLogs(activeServer.id, e.currentTarget.checked)}
                />
              </Group>
              {state.errors[activeServer.id] && (
                <NoticeAlert notice={{ ok: false, text: state.errors[activeServer.id]! }} onClose={() => controller.dismiss(activeServer.id)} />
              )}
              <ServerLogs state={state} controller={controller} serverId={activeServer.id} collecting={Boolean(activeServer.collectLogs)} />
            </>
          )}
        </Stack>
      </Tabs.Panel>

      <Tabs.Panel value="agents">
        <AgentsCollectorsPanel ops={ops} servers={servers} />
      </Tabs.Panel>

      <Tabs.Panel value="jobs">
        <JobsAuditPanel ops={ops} />
      </Tabs.Panel>
    </Tabs>
  );
}
