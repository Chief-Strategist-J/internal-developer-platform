"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Code, Group, NumberInput, Paper, Select, SimpleGrid, Stack, Table, Text, TextInput, Title } from "@mantine/core";
import {
  IaCCostSummaryModel,
  IaCDriftFindingModel,
  IaCModuleModel,
  IaCPlanPreviewModel,
  IaCResourceModel,
  IaCRunModel,
  IaCSavingsModel,
  IaCSettingsModel,
  InfrastructureAsCodeHttpAdapter
} from "../adapter/infrastructure-as-code.adapter";

function runBadgeColor(status: string): string {
  if (status === "SUCCEEDED") return "green";
  if (status === "FAILED" || status === "BLOCKED") return "red";
  if (status === "AWAITING_APPROVAL") return "yellow";
  if (status === "CANCELLED") return "gray";
  return "olive";
}

export function InfrastructureAsCodeViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new InfrastructureAsCodeHttpAdapter(baseUrl), [baseUrl]);
  const [modules, setModules] = useState<readonly IaCModuleModel[]>([]);
  const [runs, setRuns] = useState<readonly IaCRunModel[]>([]);
  const [resources, setResources] = useState<readonly IaCResourceModel[]>([]);
  const [cost, setCost] = useState<IaCCostSummaryModel | null>(null);
  const [savings, setSavings] = useState<readonly IaCSavingsModel[]>([]);
  const [drift, setDrift] = useState<readonly IaCDriftFindingModel[]>([]);
  const [settings, setSettings] = useState<IaCSettingsModel | null>(null);
  const [preview, setPreview] = useState<IaCPlanPreviewModel | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [cloud, setCloud] = useState("gcp");
  const [env, setEnv] = useState("staging");
  const [moduleName, setModuleName] = useState("");
  const [moduleVersion, setModuleVersion] = useState("1.0.0");
  const [sizeClass, setSizeClass] = useState("small");
  const [region, setRegion] = useState("us-central1");
  const [budgetUsd, setBudgetUsd] = useState(5000);
  const [thresholdUsd, setThresholdUsd] = useState(500);

  const load = useCallback(async () => {
    if (!token) {
      setModules([]);
      setRuns([]);
      setResources([]);
      setCost(null);
      setSavings([]);
      setDrift([]);
      setSettings(null);
      return;
    }
    const [mRes, rRes, resRes, cRes, savRes, dRes, setRes] = await Promise.all([
      api.listModules(token),
      api.listRuns(token),
      api.listResources(token),
      api.getCostSummary(token),
      api.listSavings(token),
      api.listDrift(token),
      api.getSettings(token)
    ]);
    if (mRes.success) {
      setModules(mRes.data);
      const firstMod = mRes.data[0];
      if (firstMod && !moduleName) {
        setModuleName(firstMod.name);
        setModuleVersion(firstMod.version);
      }
    }
    if (rRes.success) setRuns(rRes.data);
    if (resRes.success) setResources(resRes.data);
    if (cRes.success) setCost(cRes.data);
    if (savRes.success) setSavings(savRes.data);
    if (dRes.success) setDrift(dRes.data);
    if (setRes.success) {
      setSettings(setRes.data);
      setBudgetUsd(setRes.data.budgetUsd);
      setThresholdUsd(setRes.data.changeThresholdUsd);
    }
    const failed = [mRes, rRes, resRes, cRes, savRes, dRes, setRes].find((r) => !r.success);
    if (failed && !failed.success) {
      setNotice({ ok: false, text: failed.error.message });
    }
  }, [api, token, moduleName]);

  useEffect(() => {
    void load();
  }, [load]);

  const buildRequest = () => ({
    cloud: cloud.trim(),
    env: env.trim(),
    module: moduleName.trim(),
    version: moduleVersion.trim(),
    inputs: { sizeClass: sizeClass.trim(), region: region.trim() }
  });

  const handlePlanPreview = async () => {
    setBusy(true);
    const res = await api.planPreview(token, buildRequest());
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setPreview(res.data);
    setNotice({ ok: res.data.policy.pass, text: `Plan ${res.data.plan.hash}: +${res.data.plan.add} ~${res.data.plan.change} -${res.data.plan.destroy} ($${res.data.cost.monthlyDelta}/mo delta)` });
  };

  const handleCreateRun = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.createRun(token, buildRequest());
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setPreview(null);
    setNotice({ ok: true, text: `IaC run ${res.data.id} queued (${res.data.status}).` });
    await load();
  };

  const handleSaveSettings = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!settings) return;
    setBusy(true);
    const res = await api.putSettings(token, settings.version, budgetUsd, thresholdUsd);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setSettings(res.data);
    setNotice({ ok: true, text: "IaC budget and threshold settings saved." });
  };

  if (!token) {
    return <SignInRequired title="Sign in to manage Infrastructure as Code" onSignIn={onSignIn} />;
  }

  return (
    <Stack>
      {notice && (
        <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
      {cost && (
        <Alert color={cost.warning ? "orange" : "olive"} title="Tenant IaC cost posture">
          <Group wrap="wrap" gap="md">
            <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>Estimated monthly: <b>${cost.estimatedMonthlyUsd.toFixed(2)}</b></Text>
            <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>Budget: <b>${cost.budgetUsd.toFixed(2)}</b></Text>
            <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>Headroom: <b>${cost.headroomUsd.toFixed(2)}</b></Text>
            {cost.warning && <Badge size="xs" color="orange">Budget warning</Badge>}
          </Group>
        </Alert>
      )}
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={4}>Plan &amp; request infrastructure run</Title>
            <form onSubmit={(e) => void handleCreateRun(e)}>
              <Stack gap="xs">
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <Select label="Cloud" value={cloud} onChange={(v) => setCloud(v || "gcp")} data={["gcp", "aws"]} />
                  <RefInput label="Environment" required value={env} onChange={(e) => setEnv(e.currentTarget.value)} />
                </SimpleGrid>
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <Select
                    label="Module"
                    searchable
                    placeholder="Select module"
                    value={moduleName || null}
                    onChange={(v) => {
                      setModuleName(v ?? "");
                      const found = modules.find((m) => m.name === v);
                      if (found) setModuleVersion(found.version);
                    }}
                    data={modules.map((m) => ({ value: m.name, label: `${m.name} (${m.version})` }))}
                  />
                  <TextInput label="Version" required value={moduleVersion} onChange={(e) => setModuleVersion(e.currentTarget.value)} />
                </SimpleGrid>
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <TextInput label="Size class" value={sizeClass} onChange={(e) => setSizeClass(e.currentTarget.value)} />
                  <TextInput label="Region" value={region} onChange={(e) => setRegion(e.currentTarget.value)} />
                </SimpleGrid>
                <Group wrap="wrap" gap="xs">
                  <Button type="button" variant="default" loading={busy} onClick={() => void handlePlanPreview()}>Preview plan</Button>
                  <Button type="submit" loading={busy}>Create run</Button>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={4}>Budget &amp; approval threshold settings</Title>
            <form onSubmit={(e) => void handleSaveSettings(e)}>
              <Stack gap="xs">
                <NumberInput label="Monthly budget (USD)" min={0} value={budgetUsd} onChange={(v) => setBudgetUsd(Number(v) || 0)} />
                <NumberInput label="Approval threshold (USD)" min={0} value={thresholdUsd} onChange={(v) => setThresholdUsd(Number(v) || 0)} />
                <Group justify="flex-end">
                  <Button type="submit" variant="default" loading={busy} disabled={!settings}>Save settings</Button>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
      </SimpleGrid>
      {preview && (
        <Alert color={preview.policy.pass ? "olive" : "red"} title={`Plan preview (${preview.changeClass})`} withCloseButton onClose={() => setPreview(null)}>
          <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>Add: {preview.plan.add} · Change: {preview.plan.change} · Destroy: {preview.plan.destroy} · Policy pass: {preview.policy.pass ? "Yes" : "No"}</Text>
        </Alert>
      )}
      <Paper withBorder p="md">
        <Stack gap="sm">
          <Group justify="space-between" wrap="wrap" gap="sm">
            <Title order={4}>IaC runs ({runs.length})</Title>
            <Button variant="default" size="xs" loading={busy} onClick={() => void load()}>Refresh</Button>
          </Group>
          <Table.ScrollContainer minWidth={720}>
            <Table striped highlightOnHover>
              <Table.Thead>
                <Table.Tr><Table.Th>Run ID</Table.Th><Table.Th>Module</Table.Th><Table.Th>Target</Table.Th><Table.Th>Status</Table.Th><Table.Th ta="right">Delta</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {runs.map((r) => (
                  <Table.Tr key={r.id}>
                    <Table.Td><Code style={{ fontVariantNumeric: "tabular-nums" }}>{r.id}</Code></Table.Td>
                    <Table.Td>{r.module}@{r.moduleVersion}</Table.Td>
                    <Table.Td>{r.cloud} / {r.env}</Table.Td>
                    <Table.Td><Badge size="xs" variant="dot" color={runBadgeColor(r.status)}>{r.status}</Badge></Table.Td>
                    <Table.Td ta="right" style={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}>${r.cost.monthlyDelta.toFixed(2)}/mo</Table.Td>
                    <Table.Td ta="right">
                      <Group gap="xs" justify="flex-end" wrap="nowrap">
                        {r.status === "AWAITING_APPROVAL" && r.planHash && (
                          <Button size="compact-xs" color="green" onClick={() => void api.approveRun(token, r.id, r.planHash ?? "").then(() => load())}>Approve</Button>
                        )}
                        {(r.status === "AWAITING_APPROVAL" || r.status === "PLANNING" || r.status === "REQUESTED") && (
                          <Button size="compact-xs" variant="light" color="red" onClick={() => void api.cancelRun(token, r.id, "Cancelled by operator").then(() => load())}>Cancel</Button>
                        )}
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!runs.length && <Alert variant="light" color="gray">No IaC runs yet.</Alert>}
        </Stack>
      </Paper>
      {resources.length > 0 && (
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={4}>Managed resources ({resources.length})</Title>
            <Table.ScrollContainer minWidth={640}>
              <Table striped>
                <Table.Thead>
                  <Table.Tr><Table.Th>Resource ID</Table.Th><Table.Th>Module</Table.Th><Table.Th>Cloud / Env</Table.Th><Table.Th ta="right">Monthly</Table.Th><Table.Th>Status</Table.Th></Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {resources.map((res) => (
                    <Table.Tr key={res.id}>
                      <Table.Td><Code style={{ fontVariantNumeric: "tabular-nums" }}>{res.id}</Code></Table.Td>
                      <Table.Td>{res.module}</Table.Td>
                      <Table.Td>{res.cloud} / {res.env}</Table.Td>
                      <Table.Td ta="right" style={{ fontVariantNumeric: "tabular-nums" }}>${res.monthlyUsd.toFixed(2)}</Table.Td>
                      <Table.Td><Badge size="xs" variant="light" color={res.status === "ACTIVE" ? "green" : "gray"}>{res.status}</Badge></Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          </Stack>
        </Paper>
      )}
      {savings.length > 0 && (
        <Group wrap="wrap" gap="sm">
          {savings.map((s) => (
            <Alert key={s.id} color="green" title={`Saving ${s.kind}: $${s.estimatedMonthlySaving}/mo`}>
              <Button size="compact-xs" onClick={() => void api.acceptSavings(token, s.id).then(() => load())}>Accept saving</Button>
            </Alert>
          ))}
        </Group>
      )}
      {drift.length > 0 && (
        <Group wrap="wrap" gap="sm">
          {drift.map((d) => (
            <Alert key={d.id} color={d.securityRelevant ? "red" : "orange"} title={`Drift: ${d.address} (${d.kind})`}>
              <Group gap="xs" wrap="wrap">
                <Button size="compact-xs" variant="default" onClick={() => void api.resolveDrift(token, d.id, "codify").then(() => load())}>Codify</Button>
                <Button size="compact-xs" variant="default" onClick={() => void api.resolveDrift(token, d.id, "revert").then(() => load())}>Revert</Button>
              </Group>
            </Alert>
          ))}
        </Group>
      )}
    </Stack>
  );
}
