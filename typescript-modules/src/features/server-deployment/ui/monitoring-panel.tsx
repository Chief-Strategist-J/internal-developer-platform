"use client";

import { useState } from "react";
import { Badge, Code, Group, Paper, SimpleGrid, Stack, Tabs, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { ServerDeploymentOpsAdapter } from "../adapter/server-deployment.ops.adapter";
import {
  COMPONENT_KINDS,
  EMPTY_INTEGRATION_FORM,
  integrationFormErrors,
  parseCsvList,
  planAllowedActions,
  toIntegrationForm,
  toSaveIntegrationRequest,
  type ComponentKind,
  type Integration,
  type IntegrationForm,
  type Plan
} from "../models/server-deployment.monitoring.model";
import type { Server } from "../models/server-deployment.model";
import { statusColor } from "./status";
import { useOpsFeedback } from "./use-ops";

/** Monitoring integrations CRUD and monitoring plans lifecycle with If-Match concurrency control. */
export function MonitoringPanel({ ops, servers }: Readonly<{ ops: ServerDeploymentOpsAdapter; servers: readonly Server[] }>) {
  const fb = useOpsFeedback();
  const [integrations, setIntegrations] = useState<readonly Integration[]>([]);
  const [selectedInt, setSelectedInt] = useState<Integration | null>(null);
  const [editingVersion, setEditingVersion] = useState<number | undefined>(undefined);
  const [intForm, setIntForm] = useState<IntegrationForm>(EMPTY_INTEGRATION_FORM);

  const [planServerId, setPlanServerId] = useState("");
  const [plans, setPlans] = useState<readonly Plan[]>([]);
  const [selectedPlan, setSelectedPlan] = useState<Plan | null>(null);
  const [keepItemsCsv, setKeepItemsCsv] = useState("");

  const intErrs = integrationFormErrors(intForm);
  const serverOpts = servers.map((s) => ({ value: s.id, label: `${s.name} (${s.host})` }));

  const refreshIntegrations = async () => setIntegrations((await ops.listIntegrations()).items);
  const refreshPlans = async () => setPlans((await ops.listPlans()).items);
  const selectPlan = (plan: Plan) => {
    setSelectedPlan(plan);
    setKeepItemsCsv((plan.items ?? []).map((i) => i.name).join(", "));
  };

  return (
    <Stack gap={UI_SPACE.lg}>
      <SectionHeader title="Monitoring" subtitle="Manage monitoring integrations and plan-approve-execute-rollback workflows." />
      {fb.error && <NoticeAlert notice={{ ok: false, text: fb.error }} onClose={fb.clear} />}
      {fb.notice && <NoticeAlert notice={{ ok: true, text: fb.notice }} onClose={fb.clear} />}

      <Tabs defaultValue="integrations">
        <Tabs.List className="portal-tabs-list" mb="md">
          <Tabs.Tab value="integrations">Integrations</Tabs.Tab>
          <Tabs.Tab value="plans">Plans</Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="integrations" pt={UI_SPACE.sm}>
          <Stack gap={UI_SPACE.sm}>
            <Group gap={UI_SPACE.sm}>
              <AppButton compact intent="secondary" loading={fb.busy["int-list"]} onClick={() => void fb.run("int-list", refreshIntegrations)}>Load integrations</AppButton>
              <AppButton compact intent="subtle" onClick={() => { setIntForm(EMPTY_INTEGRATION_FORM); setEditingVersion(undefined); setSelectedInt(null); }}>New integration</AppButton>
            </Group>
            {integrations.length === 0 && <Text size="sm" c="dimmed">No integrations loaded.</Text>}
            {integrations.map((item) => (
              <Group key={item.name} gap={UI_SPACE.sm} wrap="wrap">
                <Text size="sm" fw={600}>{item.name}</Text>
                <Badge color={THEME_STATUS_COLOR.info}>{item.kind}</Badge>
                <Text size="xs" c="dimmed">monitors: {item.monitors} · v{item.version}</Text>
                <AppButton compact intent="subtle" loading={fb.busy[`int:${item.name}`]} onClick={() => void fb.run(`int:${item.name}`, async () => {
                  const full = await ops.getIntegration(item.name);
                  setSelectedInt(full);
                  setEditingVersion(full.version);
                  setIntForm(toIntegrationForm(full));
                })}>Edit</AppButton>
                <AppButton compact intent="danger" loading={fb.busy[`int-del:${item.name}`]} confirmTitle="Delete integration" confirmLabel="Delete" confirmMessage={`Delete monitoring integration ${item.name} (v${item.version})?`} onClick={() => void fb.run(`int-del:${item.name}`, async () => {
                  await ops.deleteIntegration(item.name, item.version);
                  if (selectedInt?.name === item.name) {
                    setSelectedInt(null);
                    setEditingVersion(undefined);
                  }
                  await refreshIntegrations();
                }, `Deleted integration ${item.name}.`)}>Delete</AppButton>
              </Group>
            ))}

            <Paper withBorder p={UI_SPACE.lg}>
              <Stack gap={UI_SPACE.sm}>
                <Text size="sm" fw={600}>{editingVersion ? `Update ${intForm.name} (If-Match "${editingVersion}")` : "Create monitoring integration"}</Text>
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <AppTextInput label="Name" required disabled={Boolean(editingVersion)} value={intForm.name} error={intForm.name ? intErrs.name : undefined} onChange={(e) => setIntForm({ ...intForm, name: e.currentTarget.value })} />
                  <AppSelect label="Kind" allowDeselect={false} data={[...COMPONENT_KINDS]} value={intForm.kind} onChange={(v) => setIntForm({ ...intForm, kind: (v ?? "collector") as ComponentKind })} />
                  <AppTextInput label="Monitors" required value={intForm.monitors} error={intForm.monitors ? intErrs.monitors : undefined} onChange={(e) => setIntForm({ ...intForm, monitors: e.currentTarget.value })} />
                  <AppTextInput label="Container image" required value={intForm.image} error={intForm.image ? intErrs.image : undefined} onChange={(e) => setIntForm({ ...intForm, image: e.currentTarget.value })} />
                  <AppTextInput label="Container port" value={intForm.containerPort} error={intForm.containerPort ? intErrs.containerPort : undefined} onChange={(e) => setIntForm({ ...intForm, containerPort: e.currentTarget.value })} />
                  <AppTextInput label="Host port" value={intForm.hostPort} error={intForm.hostPort ? intErrs.hostPort : undefined} onChange={(e) => setIntForm({ ...intForm, hostPort: e.currentTarget.value })} />
                  <AppTextInput label="Arguments (comma-separated)" value={intForm.argumentsCsv} onChange={(e) => setIntForm({ ...intForm, argumentsCsv: e.currentTarget.value })} />
                  <AppTextInput label="Existing container (optional)" value={intForm.container} onChange={(e) => setIntForm({ ...intForm, container: e.currentTarget.value })} />
                </SimpleGrid>
                <AppTextarea label="Mounts JSON (optional)" placeholder='[{"source":"/proc","target":"/host/proc"}]' minRows={2} value={intForm.mountsJson} error={intForm.mountsJson ? intErrs.mountsJson : undefined} onChange={(e) => setIntForm({ ...intForm, mountsJson: e.currentTarget.value })} />
                <Group justify="flex-end">
                  <AppButton compact disabled={Object.keys(intErrs).length > 0} loading={fb.busy["int-save"]} onClick={() => void fb.run("int-save", async () => {
                    const saved = await ops.saveIntegration(intForm.name.trim(), toSaveIntegrationRequest(intForm), editingVersion);
                    setSelectedInt(saved);
                    setEditingVersion(saved.version);
                    await refreshIntegrations();
                  }, "Integration saved.")}>{editingVersion ? "Update integration" : "Save integration"}</AppButton>
                </Group>
              </Stack>
            </Paper>
          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="plans" pt={UI_SPACE.sm}>
          <Stack gap={UI_SPACE.sm}>
            <Group align="flex-end" gap={UI_SPACE.sm} wrap="wrap">
              <AppSelect label="Server for new plan" searchable emptyMessage="Add a server first" data={serverOpts} value={planServerId || null} onChange={(v) => setPlanServerId(v ?? "")} />
              <AppButton compact intent="secondary" disabled={!planServerId} loading={fb.busy["plan-gen-v"]} onClick={() => void fb.run("plan-gen-v", () => ops.validateGeneratePlan({ serverId: planServerId }), "Plan generation preconditions are valid.")}>Validate generate</AppButton>
              <AppButton compact disabled={!planServerId} loading={fb.busy["plan-gen"]} onClick={() => void fb.run("plan-gen", async () => {
                const created = await ops.generatePlan({ serverId: planServerId });
                selectPlan(created);
                await refreshPlans();
              }, "Monitoring plan generated.")}>Generate plan</AppButton>
              <AppButton compact intent="secondary" loading={fb.busy["plan-list"]} onClick={() => void fb.run("plan-list", refreshPlans)}>Load plans</AppButton>
            </Group>
            {plans.length === 0 && <Text size="sm" c="dimmed">No monitoring plans loaded.</Text>}
            {plans.map((p) => (
              <Group key={p.id} gap={UI_SPACE.sm} wrap="wrap">
                <Badge color={statusColor(p.status)}>{p.status}</Badge>
                <Code>{p.id}</Code>
                <Text size="xs" c="dimmed">server {p.serverId} · v{p.version} · {(p.items ?? []).length} items</Text>
                <AppButton compact intent="subtle" loading={fb.busy[`plan:${p.id}`]} onClick={() => void fb.run(`plan:${p.id}`, async () => selectPlan(await ops.getPlan(p.id)))}>Open</AppButton>
              </Group>
            ))}

            {selectedPlan && (() => {
              const allowed = planAllowedActions(selectedPlan.status);
              const refreshOne = async (next: Plan) => {
                selectPlan(next);
                await refreshPlans();
              };
              return (
                <Paper withBorder p={UI_SPACE.lg}>
                  <Stack gap={UI_SPACE.sm}>
                    <Group gap={UI_SPACE.sm} wrap="wrap">
                      <Text size="sm" fw={600}>Plan</Text>
                      <Code>{selectedPlan.id}</Code>
                      <Badge color={statusColor(selectedPlan.status)}>{selectedPlan.status}</Badge>
                      <Text size="xs" c="dimmed">v{selectedPlan.version}</Text>
                      <AppButton compact intent="subtle" loading={fb.busy["plan-exec-read"]} onClick={() => void fb.run("plan-exec-read", async () => selectPlan(await ops.getPlanExecution(selectedPlan.id)))}>Refresh execution</AppButton>
                      <AppButton compact intent="secondary" loading={fb.busy["plan-val"]} onClick={() => void fb.run("plan-val", () => ops.validatePlan(selectedPlan.id), "Plan passed validation.")}>Validate plan</AppButton>
                    </Group>
                    {selectedPlan.failure && <NoticeAlert notice={{ ok: false, text: selectedPlan.failure }} />}
                    {(selectedPlan.warnings ?? []).map((w) => <NoticeAlert key={w} notice={{ ok: false, severity: "warning", text: w }} />)}
                    {(selectedPlan.items ?? []).map((item) => (
                      <Group key={`${item.name}:${item.action}`} gap={UI_SPACE.sm} wrap="wrap">
                        <Badge color={statusColor(item.state)}>{item.state}</Badge>
                        <Badge color={THEME_STATUS_COLOR.neutral}>{item.action}</Badge>
                        <Text size="sm">{item.name} ({item.kind})</Text>
                        <Code>{item.spec.image}</Code>
                      </Group>
                    ))}
                    {allowed.modify && (
                      <Group align="flex-end" gap={UI_SPACE.sm} wrap="wrap">
                        <AppTextInput label="Keep items (comma-separated)" value={keepItemsCsv} onChange={(e) => setKeepItemsCsv(e.currentTarget.value)} />
                        <AppButton compact intent="secondary" loading={fb.busy["plan-patch"]} onClick={() => void fb.run("plan-patch", async () => refreshOne(await ops.modifyPlan(selectedPlan.id, { items: parseCsvList(keepItemsCsv) }, selectedPlan.version)), "Plan items updated.")}>Update items</AppButton>
                      </Group>
                    )}
                    <Group gap={UI_SPACE.sm} wrap="wrap">
                      <AppButton compact intent="secondary" loading={fb.busy["pa-v"]} onClick={() => void fb.run("pa-v", () => ops.validateApprovePlan(selectedPlan.id), "Approve is valid.")}>Validate approve</AppButton>
                      <AppButton compact disabled={!allowed.approve} loading={fb.busy["pa"]} onClick={() => void fb.run("pa", async () => refreshOne(await ops.approvePlan(selectedPlan.id, selectedPlan.version)), "Plan approved.")}>Approve</AppButton>

                      <AppButton compact intent="secondary" loading={fb.busy["pr-v"]} onClick={() => void fb.run("pr-v", () => ops.validateRejectPlan(selectedPlan.id), "Reject is valid.")}>Validate reject</AppButton>
                      <AppButton compact intent="danger" disabled={!allowed.reject} loading={fb.busy["pr"]} confirmTitle="Reject plan" confirmLabel="Reject" confirmMessage={`Reject monitoring plan ${selectedPlan.id}?`} onClick={() => void fb.run("pr", async () => refreshOne(await ops.rejectPlan(selectedPlan.id, selectedPlan.version)), "Plan rejected.")}>Reject</AppButton>

                      <AppButton compact intent="secondary" loading={fb.busy["pe-v"]} onClick={() => void fb.run("pe-v", () => ops.validateExecutePlan(selectedPlan.id), "Execute is valid.")}>Validate execute</AppButton>
                      <AppButton compact disabled={!allowed.execute} loading={fb.busy["pe"]} confirmTitle="Execute monitoring plan" confirmLabel="Execute" confirmMessage={`Apply monitoring plan ${selectedPlan.id} on server ${selectedPlan.serverId}? This runs the plan's steps there and can install monitoring software. Services it changes may restart.`} onClick={() => void fb.run("pe", async () => refreshOne(await ops.executePlan(selectedPlan.id, selectedPlan.version)), "Plan execution started.")}>Execute</AppButton>

                      <AppButton compact intent="secondary" loading={fb.busy["prb-v"]} onClick={() => void fb.run("prb-v", () => ops.validateRollbackPlan(selectedPlan.id), "Rollback is valid.")}>Validate rollback</AppButton>
                      <AppButton compact intent="danger" disabled={!allowed.rollback} loading={fb.busy["prb"]} confirmTitle="Rollback monitoring plan" confirmLabel="Rollback" confirmMessage={`Roll back monitoring plan ${selectedPlan.id}?`} onClick={() => void fb.run("prb", async () => refreshOne(await ops.rollbackPlan(selectedPlan.id, selectedPlan.version)), "Plan rollback started.")}>Rollback</AppButton>
                    </Group>
                  </Stack>
                </Paper>
              );
            })()}
          </Stack>
        </Tabs.Panel>
      </Tabs>
    </Stack>
  );
}
