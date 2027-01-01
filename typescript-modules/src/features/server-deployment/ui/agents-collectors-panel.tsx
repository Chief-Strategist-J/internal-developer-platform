"use client";

import { useState } from "react";
import { Badge, Code, Group, Paper, SimpleGrid, Stack, Tabs, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { AppSecretInput } from "../../../shared/ui/inputs/secret-input";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { RichTable, TwoLine } from "../../../shared/ui/rich-table";
import { ServerDeploymentOpsAdapter } from "../adapter/server-deployment.ops.adapter";
import {
  EMPTY_COMPONENT_CHANGE,
  componentChangeErrors,
  enrollFormErrors,
  enrollmentFormErrors,
  registerCollectorErrors,
  toChangeComponentRequest,
  type Component,
  type ComponentChangeForm,
  type ComponentState
} from "../models/server-deployment.agents.model";
import type { RemoteCommand } from "../models/server-deployment.discovery.model";
import type { ComponentSpec } from "../models/server-deployment.monitoring.model";
import type { Server } from "../models/server-deployment.model";
import { LogBox } from "./status";
import { useOpsFeedback } from "./use-ops";

/** Agents, enrollment tokens, self-registration, and collectors lifecycle management. */
export function AgentsCollectorsPanel({ ops, servers }: Readonly<{ ops: ServerDeploymentOpsAdapter; servers: readonly Server[] }>) {
  const fb = useOpsFeedback();
  const serverOpts = servers.map((s) => ({ value: s.id, label: `${s.name} (${s.host})` }));

  // Agents state
  const [agents, setAgents] = useState<readonly Component[]>([]);
  const [agent, setAgent] = useState<Component | null>(null);
  const [agentHealth, setAgentHealth] = useState<ComponentState | null>(null);
  const [agentVersion, setAgentVersion] = useState<Component | null>(null);
  const [agentConfig, setAgentConfig] = useState<ComponentSpec | null>(null);
  const [agentAudit, setAgentAudit] = useState<readonly RemoteCommand[]>([]);
  const [agentChange, setAgentChange] = useState<ComponentChangeForm>(EMPTY_COMPONENT_CHANGE);

  // Enrollment & register state
  const [enrollServerId, setEnrollServerId] = useState("");
  const [enrollTtl, setEnrollTtl] = useState("900");
  const [issuedExpiresAt, setIssuedExpiresAt] = useState<string | null>(null);
  const [issuedToken, setIssuedToken] = useState<string | null>(null);
  const [regToken, setRegToken] = useState("");
  const [regName, setRegName] = useState("");
  const [regContainer, setRegContainer] = useState("");

  // Collectors state
  const [collectors, setCollectors] = useState<readonly Component[]>([]);
  const [collector, setCollector] = useState<Component | null>(null);
  const [collServerId, setCollServerId] = useState("");
  const [collIntegration, setCollIntegration] = useState("");
  const [collStatus, setCollStatus] = useState<ComponentState | null>(null);
  const [collConfig, setCollConfig] = useState<ComponentSpec | null>(null);
  const [collTargets, setCollTargets] = useState<Component | null>(null);
  const [collErrors, setCollErrors] = useState<string | null>(null);
  const [collAudit, setCollAudit] = useState<readonly RemoteCommand[]>([]);
  const [collChange, setCollChange] = useState<ComponentChangeForm>(EMPTY_COMPONENT_CHANGE);

  const agentChangeErrs = componentChangeErrors(agentChange);
  const collChangeErrs = componentChangeErrors(collChange);
  const tokenErrs = enrollmentFormErrors(enrollServerId, enrollTtl);
  const regErrs = enrollFormErrors({ token: regToken, name: regName, container: regContainer });
  const createCollErrs = registerCollectorErrors({ serverId: collServerId, integration: collIntegration });

  const agentDetail = agent && (
              <Paper withBorder p={UI_SPACE.lg}>
                <Stack gap={UI_SPACE.sm}>
                  <Group gap={UI_SPACE.sm} wrap="wrap">
                    <Text size="sm" fw={600}>{agent.name}</Text>
                    <Code>{agent.id}</Code>
                    <Badge color={THEME_STATUS_COLOR.info}>{agent.kind}</Badge>
                  </Group>
                  <Group gap={UI_SPACE.sm} wrap="wrap">
                    <AppButton compact intent="secondary" loading={fb.busy["ag-health"]} onClick={() => void fb.run("ag-health", async () => setAgentHealth(await ops.getAgentHealth(agent.id)))}>Health</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["ag-ver"]} onClick={() => void fb.run("ag-ver", async () => setAgentVersion(await ops.getAgentVersion(agent.id)))}>Version</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["ag-cfg-get"]} onClick={() => void fb.run("ag-cfg-get", async () => setAgentConfig(await ops.getAgentConfig(agent.id)))}>Get config</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["ag-audit"]} onClick={() => void fb.run("ag-audit", async () => setAgentAudit((await ops.getAgentAudit(agent.id)).items))}>Audit</AppButton>
                  </Group>
                  {agentHealth && <Badge color={agentHealth.running ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>{agentHealth.state} · restarts {agentHealth.restarts}</Badge>}
                  {agentVersion && <Code>{agentVersion.spec.image}</Code>}
                  {agentConfig && <Code block>{JSON.stringify(agentConfig, null, 2)}</Code>}
                  <SimpleGrid cols={{ base: 1, sm: 2 }}>
                    <AppTextInput label="Image" value={agentChange.image} onChange={(e) => setAgentChange({ ...agentChange, image: e.currentTarget.value })} />
                    <AppTextInput label="Arguments (comma-separated)" value={agentChange.argumentsCsv} onChange={(e) => setAgentChange({ ...agentChange, argumentsCsv: e.currentTarget.value })} />
                    <AppTextInput label="Container port" value={agentChange.containerPort} error={agentChange.containerPort ? agentChangeErrs.containerPort : undefined} onChange={(e) => setAgentChange({ ...agentChange, containerPort: e.currentTarget.value })} />
                    <AppTextInput label="Host port" value={agentChange.hostPort} error={agentChange.hostPort ? agentChangeErrs.hostPort : undefined} onChange={(e) => setAgentChange({ ...agentChange, hostPort: e.currentTarget.value })} />
                  </SimpleGrid>
                  <AppTextarea label="Mounts JSON (optional)" minRows={2} value={agentChange.mountsJson} error={agentChange.mountsJson ? agentChangeErrs.mountsJson : undefined} onChange={(e) => setAgentChange({ ...agentChange, mountsJson: e.currentTarget.value })} />
                  <Group gap={UI_SPACE.sm} wrap="wrap">
                    <AppButton compact intent="secondary" disabled={Object.keys(agentChangeErrs).length > 0} loading={fb.busy["ag-cv"]} onClick={() => void fb.run("ag-cv", () => ops.validateUpdateAgentConfig(agent.id, toChangeComponentRequest(agentChange)), "Config update valid.")}>Validate config</AppButton>
                    <AppButton compact disabled={Object.keys(agentChangeErrs).length > 0} loading={fb.busy["ag-c"]} onClick={() => void fb.run("ag-c", () => ops.updateAgentConfig(agent.id, toChangeComponentRequest(agentChange)), "Config plan created.")}>Update config</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["ag-rv"]} onClick={() => void fb.run("ag-rv", () => ops.validateRestartAgent(agent.id), "Restart valid.")}>Validate restart</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["ag-r"]} onClick={() => void fb.run("ag-r", () => ops.restartAgent(agent.id), "Restart plan created.")}>Restart</AppButton>
                    <AppButton compact intent="secondary" disabled={Object.keys(agentChangeErrs).length > 0} loading={fb.busy["ag-uv"]} onClick={() => void fb.run("ag-uv", () => ops.validateUpgradeAgent(agent.id, toChangeComponentRequest(agentChange)), "Upgrade valid.")}>Validate upgrade</AppButton>
                    <AppButton compact disabled={Object.keys(agentChangeErrs).length > 0} loading={fb.busy["ag-u"]} onClick={() => void fb.run("ag-u", () => ops.upgradeAgent(agent.id, toChangeComponentRequest(agentChange)), "Upgrade plan created.")}>Upgrade</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["ag-unv"]} onClick={() => void fb.run("ag-unv", () => ops.validateUninstallAgent(agent.id), "Uninstall valid.")}>Validate uninstall</AppButton>
                    <AppButton compact intent="danger" loading={fb.busy["ag-un"]} confirmTitle="Uninstall agent" confirmLabel="Uninstall" confirmMessage={`Create uninstall plan for agent ${agent.name}?`} onClick={() => void fb.run("ag-un", () => ops.uninstallAgent(agent.id), "Uninstall plan created.")}>Uninstall</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["ag-rev-v"]} onClick={() => void fb.run("ag-rev-v", () => ops.validateRevokeAgent(agent.id), "Revoke valid.")}>Validate revoke</AppButton>
                    <AppButton compact intent="danger" loading={fb.busy["ag-rev"]} confirmTitle="Revoke agent" confirmLabel="Revoke" confirmMessage={`Revoke agent ${agent.name} immediately?`} onClick={() => void fb.run("ag-rev", async () => {
                      await ops.revokeAgent(agent.id);
                      setAgents((await ops.listAgents()).items);
                      setAgent(null);
                    }, "Agent revoked.")}>Revoke</AppButton>
                  </Group>
                  {agentAudit.length > 0 && (
                    <Stack gap={4}>
                      <Text size="sm" fw={600}>Audit commands</Text>
                      {agentAudit.map((cmd) => (
                        <Group key={cmd.id} gap={UI_SPACE.sm} wrap="wrap">
                          <Badge color={cmd.succeeded ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>{cmd.succeeded ? "OK" : "ERR"}</Badge>
                          <Code>{cmd.command}</Code>
                        </Group>
                      ))}
                    </Stack>
                  )}
                </Stack>
              </Paper>
  );

  const collectorDetail = collector && (
              <Paper withBorder p={UI_SPACE.lg}>
                <Stack gap={UI_SPACE.sm}>
                  <Group gap={UI_SPACE.sm} wrap="wrap">
                    <Text size="sm" fw={600}>{collector.name}</Text>
                    <Code>{collector.id}</Code>
                  </Group>
                  <Group gap={UI_SPACE.sm} wrap="wrap">
                    <AppButton compact intent="secondary" loading={fb.busy["col-st"]} onClick={() => void fb.run("col-st", async () => setCollStatus(await ops.getCollectorStatus(collector.id)))}>Status</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["col-cfg"]} onClick={() => void fb.run("col-cfg", async () => setCollConfig(await ops.getCollectorConfig(collector.id)))}>Config</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["col-tgt"]} onClick={() => void fb.run("col-tgt", async () => setCollTargets(await ops.getCollectorTargets(collector.id)))}>Targets</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["col-err"]} onClick={() => void fb.run("col-err", async () => setCollErrors((await ops.getCollectorErrors(collector.id)).log))}>Errors</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["col-val"]} onClick={() => void fb.run("col-val", async () => setCollStatus(await ops.validateCollector(collector.id)), "Collector validated.")}>Validate state</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["col-aud"]} onClick={() => void fb.run("col-aud", async () => setCollAudit((await ops.getCollectorAudit(collector.id)).items))}>Audit</AppButton>
                  </Group>
                  {collStatus && <Badge color={collStatus.running ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>{collStatus.state} · restarts {collStatus.restarts}</Badge>}
                  {collConfig && <Code block>{JSON.stringify(collConfig, null, 2)}</Code>}
                  {collTargets && <Code block>{JSON.stringify(collTargets.spec, null, 2)}</Code>}
                  {collErrors !== null && <LogBox text={collErrors} />}
                  <SimpleGrid cols={{ base: 1, sm: 2 }}>
                    <AppTextInput label="Image" value={collChange.image} onChange={(e) => setCollChange({ ...collChange, image: e.currentTarget.value })} />
                    <AppTextInput label="Arguments (comma-separated)" value={collChange.argumentsCsv} onChange={(e) => setCollChange({ ...collChange, argumentsCsv: e.currentTarget.value })} />
                    <AppTextInput label="Container port" value={collChange.containerPort} error={collChange.containerPort ? collChangeErrs.containerPort : undefined} onChange={(e) => setCollChange({ ...collChange, containerPort: e.currentTarget.value })} />
                    <AppTextInput label="Host port" value={collChange.hostPort} error={collChange.hostPort ? collChangeErrs.hostPort : undefined} onChange={(e) => setCollChange({ ...collChange, hostPort: e.currentTarget.value })} />
                  </SimpleGrid>
                  <Group gap={UI_SPACE.sm} wrap="wrap">
                    <AppButton compact intent="secondary" disabled={Object.keys(collChangeErrs).length > 0} loading={fb.busy["col-cfv"]} onClick={() => void fb.run("col-cfv", () => ops.validateConfigureCollector(collector.id, toChangeComponentRequest(collChange)), "Configure valid.")}>Validate configure</AppButton>
                    <AppButton compact disabled={Object.keys(collChangeErrs).length > 0} loading={fb.busy["col-cf"]} onClick={() => void fb.run("col-cf", () => ops.configureCollector(collector.id, toChangeComponentRequest(collChange)), "Configure plan created.")}>Configure</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["col-rv"]} onClick={() => void fb.run("col-rv", () => ops.validateRestartCollector(collector.id), "Restart valid.")}>Validate restart</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["col-r"]} onClick={() => void fb.run("col-r", () => ops.restartCollector(collector.id), "Restart plan created.")}>Restart</AppButton>
                  </Group>
                  {collAudit.length > 0 && (
                    <Stack gap={4}>
                      <Text size="sm" fw={600}>Audit commands</Text>
                      {collAudit.map((cmd) => (
                        <Group key={cmd.id} gap={UI_SPACE.sm} wrap="wrap">
                          <Badge color={cmd.succeeded ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>{cmd.succeeded ? "OK" : "ERR"}</Badge>
                          <Code>{cmd.command}</Code>
                        </Group>
                      ))}
                    </Stack>
                  )}
                </Stack>
              </Paper>
  );

  return (
    <Stack gap={UI_SPACE.lg}>
      <SectionHeader title="Agents &amp; Collectors" subtitle="Inspect, configure, upgrade, restart, revoke, uninstall, and enroll host agents and collectors." />
      {fb.error && <NoticeAlert notice={{ ok: false, text: fb.error }} onClose={fb.clear} />}
      {fb.notice && <NoticeAlert notice={{ ok: true, text: fb.notice }} onClose={fb.clear} />}

      <Tabs defaultValue="agents">
        <Tabs.List className="portal-tabs-list" mb="md">
          <Tabs.Tab value="agents">Agents</Tabs.Tab>
          <Tabs.Tab value="enrollment">Enrollment &amp; register</Tabs.Tab>
          <Tabs.Tab value="collectors">Collectors</Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="agents" pt={UI_SPACE.sm}>
          <Stack gap={UI_SPACE.sm}>
            <Group gap={UI_SPACE.sm}>
              <AppButton compact intent="secondary" loading={fb.busy["ag-list"]} onClick={() => void fb.run("ag-list", async () => setAgents((await ops.listAgents()).items))}>Load agents</AppButton>
            </Group>
            <RichTable
              title="Agents"
              rows={agents}
              rowKey={(c) => c.id}
              empty="No agents loaded."
              open={agent?.id}
              onToggle={(row, next) => {
                setAgentHealth(null);
                setAgentVersion(null);
                setAgentConfig(null);
                setAgentAudit([]);
                if (!next) setAgent(null);
                else void fb.run(`ag:${row.id}`, async () => setAgent(await ops.getAgent(row.id)));
              }}
              detail={() => agentDetail}
              columns={[
                { header: "Name", cell: (c) => <TwoLine title={c.name} sub={c.id} />, sort: (c) => c.name },
                { header: "Server", cell: (c) => <Text size="xs">{servers.find((s) => s.id === c.serverId)?.name ?? c.serverId}</Text> }
              ]}
            />

          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="enrollment" pt={UI_SPACE.sm}>
          <Stack gap={UI_SPACE.lg}>
            <Paper withBorder p={UI_SPACE.lg}>
              <Stack gap={UI_SPACE.sm}>
                <Text size="sm" fw={600}>Issue enrollment token</Text>
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <AppSelect label="Server" searchable emptyMessage="Add a server first" data={serverOpts} value={enrollServerId || null} onChange={(v) => setEnrollServerId(v ?? "")} />
                  <AppTextInput label="TTL (seconds)" value={enrollTtl} error={enrollTtl ? tokenErrs.ttlSeconds : undefined} onChange={(e) => setEnrollTtl(e.currentTarget.value)} />
                </SimpleGrid>
                <Group gap={UI_SPACE.sm}>
                  <AppButton compact intent="secondary" disabled={Object.keys(tokenErrs).length > 0} loading={fb.busy["tok-v"]} onClick={() => void fb.run("tok-v", () => ops.validateEnrollmentToken({ serverId: enrollServerId, ttlSeconds: Number(enrollTtl) }), "Enrollment token request valid.")}>Validate</AppButton>
                  <AppButton compact disabled={Object.keys(tokenErrs).length > 0} loading={fb.busy["tok"]} onClick={() => void fb.run("tok", async () => {
                    const out = await ops.createEnrollmentToken({ serverId: enrollServerId, ttlSeconds: Number(enrollTtl) });
                    setIssuedToken(out.token);
                    setIssuedExpiresAt(out.expiresAt);
                  }, "Enrollment token issued (shown once).")}>Issue token</AppButton>
                </Group>
                {issuedToken && (
                  <Stack gap={UI_SPACE.sm}>
                    <AppSecretInput label="One-time enrollment token" readOnly value={issuedToken} description={`Expires ${issuedExpiresAt ? new Date(issuedExpiresAt).toLocaleString() : "soon"}. Clear when copied.`} />
                    <Group>
                      <AppButton compact intent="subtle" onClick={() => { setIssuedToken(null); setIssuedExpiresAt(null); }}>Clear token from screen</AppButton>
                    </Group>
                  </Stack>
                )}
              </Stack>
            </Paper>

            <Paper withBorder p={UI_SPACE.lg}>
              <Stack gap={UI_SPACE.sm}>
                <Text size="sm" fw={600}>Register agent with enrollment token</Text>
                <AppSecretInput label="Enrollment token" required autoComplete="off" value={regToken} error={regToken ? regErrs.token : undefined} onChange={(e) => setRegToken(e.currentTarget.value)} />
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <AppTextInput label="Agent name" required value={regName} error={regName ? regErrs.name : undefined} onChange={(e) => setRegName(e.currentTarget.value)} />
                  <AppTextInput label="Container name/ID" required value={regContainer} error={regContainer ? regErrs.container : undefined} onChange={(e) => setRegContainer(e.currentTarget.value)} />
                </SimpleGrid>
                <Group gap={UI_SPACE.sm}>
                  <AppButton compact intent="secondary" disabled={Object.keys(regErrs).length > 0} loading={fb.busy["reg-v"]} onClick={() => void fb.run("reg-v", () => ops.validateRegisterAgent({ token: regToken, name: regName.trim(), container: regContainer.trim() }), "Agent registration valid.")}>Validate</AppButton>
                  <AppButton compact disabled={Object.keys(regErrs).length > 0} loading={fb.busy["reg"]} onClick={() => void fb.run("reg", async () => {
                    const tokenValue = regToken;
                    setRegToken("");
                    await ops.registerAgent({ token: tokenValue, name: regName.trim(), container: regContainer.trim() });
                    setRegName("");
                    setRegContainer("");
                    setAgents((await ops.listAgents()).items);
                  }, "Agent registered.")}>Register agent</AppButton>
                </Group>
              </Stack>
            </Paper>
          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="collectors" pt={UI_SPACE.sm}>
          <Stack gap={UI_SPACE.sm}>
            <Group align="flex-end" gap={UI_SPACE.sm} wrap="wrap">
              <AppSelect label="Server" searchable emptyMessage="Add a server first" data={serverOpts} value={collServerId || null} onChange={(v) => setCollServerId(v ?? "")} />
              <AppTextInput label="Integration name" value={collIntegration} error={collIntegration ? createCollErrs.integration : undefined} onChange={(e) => setCollIntegration(e.currentTarget.value)} />
              <AppButton compact intent="secondary" disabled={Object.keys(createCollErrs).length > 0} loading={fb.busy["col-cv"]} onClick={() => void fb.run("col-cv", () => ops.validateCreateCollector({ serverId: collServerId, integration: collIntegration.trim() }), "Collector request valid.")}>Validate create</AppButton>
              <AppButton compact disabled={Object.keys(createCollErrs).length > 0} loading={fb.busy["col-c"]} onClick={() => void fb.run("col-c", async () => {
                await ops.createCollector({ serverId: collServerId, integration: collIntegration.trim() });
                setCollIntegration("");
                setCollectors((await ops.listCollectors()).items);
              }, "Collector install plan created.")}>Create collector</AppButton>
              <AppButton compact intent="secondary" loading={fb.busy["col-list"]} onClick={() => void fb.run("col-list", async () => setCollectors((await ops.listCollectors()).items))}>Load collectors</AppButton>
            </Group>
            <RichTable
              title="Collectors"
              rows={collectors}
              rowKey={(c) => c.id}
              empty="No collectors loaded."
              open={collector?.id}
              onToggle={(row, next) => {
                setCollStatus(null);
                setCollConfig(null);
                setCollTargets(null);
                setCollErrors(null);
                setCollAudit([]);
                if (!next) setCollector(null);
                else void fb.run(`col:${row.id}`, async () => setCollector(await ops.getCollector(row.id)));
              }}
              detail={() => collectorDetail}
              columns={[
                { header: "Name", cell: (c) => <TwoLine title={c.name} sub={c.id} />, sort: (c) => c.name },
                { header: "Server", cell: (c) => <Text size="xs">{servers.find((s) => s.id === c.serverId)?.name ?? c.serverId}</Text> }
              ]}
            />

          </Stack>
        </Tabs.Panel>
      </Tabs>
    </Stack>
  );
}
