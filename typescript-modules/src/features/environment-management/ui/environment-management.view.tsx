"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Fieldset, Group, NumberInput, Select, SimpleGrid, Stack, Table, Text, TextInput } from "@mantine/core";
import {
  CrossEnvFlowModel,
  EnvironmentManagementHttpAdapter,
  EnvironmentMode,
  EnvironmentModel,
  EnvironmentPlanModel,
  EnvironmentState,
  EnvironmentTypeModel,
  extractTenantFromToken,
  FlowKind,
  OnboardingMode,
  TenantProjectModel
} from "../adapter/environment-management.adapter";

const ENV_COLORS: Record<EnvironmentState, string> = {
  REQUESTED: "olive",
  PENDING_APPROVAL: "yellow",
  ADOPTING: "yellow",
  ADOPTION_BLOCKED: "red",
  PROVISIONING: "olive",
  READY: "green",
  FAILED_NEEDS_HUMAN: "red",
  TEARING_DOWN: "orange",
  RETIRING: "orange",
  RETIRED: "gray"
};

export function EnvironmentManagementViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new EnvironmentManagementHttpAdapter(baseUrl), [baseUrl]);
  const [envs, setEnvs] = useState<readonly EnvironmentModel[]>([]);
  const [envTypes, setEnvTypes] = useState<readonly EnvironmentTypeModel[]>([]);
  const [flows, setFlows] = useState<readonly CrossEnvFlowModel[]>([]);
  const [projects, setProjects] = useState<readonly TenantProjectModel[]>([]);
  const [planResult, setPlanResult] = useState<EnvironmentPlanModel | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [tenantRef, setTenantRef] = useState(() => extractTenantFromToken(token));
  const [appRef, setAppRef] = useState("");
  const [typeRef, setTypeRef] = useState("");
  const [mode, setMode] = useState<EnvironmentMode>("create");
  const [regionsInput, setRegionsInput] = useState("us-central1");

  const [flowSource, setFlowSource] = useState("");
  const [flowTarget, setFlowTarget] = useState("");
  const [flowKind, setFlowKind] = useState<FlowKind>("promotion");
  const [flowTtl, setFlowTtl] = useState(3600);

  const [gcpProjectId, setGcpProjectId] = useState("");
  const [onboardingMode, setOnboardingMode] = useState<OnboardingMode>("CREATE_NEW");

  useEffect(() => {
    const derived = extractTenantFromToken(token);
    if (derived) setTenantRef(derived);
  }, [token]);

  const load = useCallback(async () => {
    if (!token) {
      setEnvs([]);
      setEnvTypes([]);
      setFlows([]);
      setProjects([]);
      return;
    }
    const [eRes, tRes, fRes, pRes] = await Promise.all([
      api.listEnvironments(token),
      api.listEnvTypes(token),
      api.listFlows(token),
      api.listProjects(token)
    ]);
    if (eRes.success) setEnvs(eRes.data);
    if (tRes.success) {
      setEnvTypes(tRes.data);
      const firstType = tRes.data[0];
      if (firstType && !typeRef) setTypeRef(firstType.id);
    }
    if (fRes.success) setFlows(fRes.data);
    if (pRes.success) setProjects(pRes.data);
    const failed = [eRes, tRes, fRes, pRes].find((r) => !r.success);
    if (failed && !failed.success) {
      setNotice({ ok: false, text: failed.error.message });
    }
  }, [api, token, typeRef]);

  useEffect(() => {
    void load();
  }, [load]);

  const buildEnvInput = () => ({
    tenant_ref: tenantRef.trim(),
    app_ref: appRef.trim(),
    type_ref: typeRef.trim(),
    mode,
    regions: regionsInput.split(",").map((r) => r.trim()).filter(Boolean)
  });

  const handlePlan = async () => {
    setBusy(true);
    const res = await api.planEnvironment(token, buildEnvInput());
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setPlanResult(res.data);
    setNotice({ ok: true, text: `Plan ready (${res.data.cost_band}).` });
  };

  const handleCreateEnv = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.createEnvironment(token, buildEnvInput());
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setAppRef("");
    setPlanResult(null);
    setNotice({ ok: true, text: `Environment ${res.data.env_uid} accepted (${res.data.state}).` });
    await load();
  };

  const handleEnvAction = async (envUid: string, action: "verify" | "drift" | "retire") => {
    setBusy(true);
    const res =
      action === "verify"
        ? await api.verifyPosture(token, envUid)
        : action === "drift"
          ? await api.scanDrift(token, envUid)
          : await api.retireEnvironment(token, envUid, "retain-snapshot");
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    if (action === "verify" && "passed" in res.data) {
      setNotice({ ok: res.data.passed, text: res.data.passed ? `Posture verified for ${envUid}.` : `Posture violations: ${(res.data.violations ?? []).join(", ")}` });
    } else if (action === "drift" && "drift_detected" in res.data) {
      setNotice({ ok: !res.data.drift_detected, text: res.data.drift_detected ? `Drift detected on ${envUid}.` : `No drift detected on ${envUid}.` });
    } else {
      setNotice({ ok: true, text: `Retirement started for ${envUid}.` });
    }
    await load();
  };

  const handleCreateFlow = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.createFlow(token, {
      source_env: flowSource.trim(),
      target_env: flowTarget.trim(),
      kind: flowKind,
      services: ["*"],
      methods: ["GET", "POST"],
      identities: ["workload"],
      direction: "egress",
      ttl_seconds: flowTtl
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setNotice({ ok: true, text: `Flow ${res.data.id} requested (${res.data.state}).` });
    await load();
  };

  const handleInitProject = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.initializeProject(token, {
      tenantId: tenantRef.trim(),
      gcpProjectId: gcpProjectId.trim(),
      mode: onboardingMode
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setGcpProjectId("");
    setNotice({ ok: true, text: `GCP project ${res.data.gcpProjectId} (${res.data.status}) initialized.` });
    await load();
  };

  if (!token) {
    return (
      <Alert title="Sign in to manage environments">
        <Button onClick={onSignIn}>Sign in</Button>
      </Alert>
    );
  }

  return (
    <Stack>
      {notice && (
        <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Fieldset legend="Plan or create environment">
          <form onSubmit={(e) => void handleCreateEnv(e)}>
            <Stack gap="xs">
              <Group grow>
                <RefInput label="Tenant ref" required value={tenantRef} onChange={(e) => setTenantRef(e.currentTarget.value)} />
                <TextInput label="App ref" placeholder="payments" required value={appRef} onChange={(e) => setAppRef(e.currentTarget.value)} />
              </Group>
              <Group grow>
                <TextInput
                  label="Environment type"
                  placeholder={envTypes[0]?.id ?? "staging"}
                  required
                  value={typeRef}
                  onChange={(e) => setTypeRef(e.currentTarget.value)}
                />
                <Select
                  label="Mode"
                  value={mode}
                  onChange={(v) => setMode((v as EnvironmentMode) || "create")}
                  data={[
                    { value: "create", label: "Create new" },
                    { value: "adopt", label: "Adopt existing" }
                  ]}
                />
              </Group>
              <TextInput label="Regions (comma-separated)" required value={regionsInput} onChange={(e) => setRegionsInput(e.currentTarget.value)} />
              <Group>
                <Button type="button" variant="default" loading={busy} onClick={() => void handlePlan()}>Dry-run plan</Button>
                <Button type="submit" loading={busy}>Create environment</Button>
              </Group>
            </Stack>
          </form>
        </Fieldset>
        <Fieldset legend="Onboard GCP project">
          <form onSubmit={(e) => void handleInitProject(e)}>
            <Stack gap="xs">
              <TextInput label="GCP project ID" placeholder="idp-tenant-prod-01" required value={gcpProjectId} onChange={(e) => setGcpProjectId(e.currentTarget.value)} />
              <Select
                label="Onboarding mode"
                value={onboardingMode}
                onChange={(v) => setOnboardingMode((v as OnboardingMode) || "CREATE_NEW")}
                data={[
                  { value: "CREATE_NEW", label: "Create new project" },
                  { value: "ATTACH_EXISTING", label: "Attach existing project" }
                ]}
              />
              <Button type="submit" variant="default" loading={busy} w="fit-content">Initialize project</Button>
            </Stack>
          </form>
        </Fieldset>
      </SimpleGrid>
      {planResult && (
        <Alert color="olive" title={`Environment plan (${planResult.cost_band})`} withCloseButton onClose={() => setPlanResult(null)}>
          <Text size="sm">Class: {planResult.class_ref} · Regions: {planResult.regions.join(", ")}</Text>
        </Alert>
      )}
      <Group justify="space-between">
        <Text fw={700}>Environments ({envs.length})</Text>
        <Button variant="default" size="xs" loading={busy} onClick={() => void load()}>Refresh</Button>
      </Group>
      <Table.ScrollContainer minWidth={600}>
  <Table striped highlightOnHover>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Env UID</Table.Th>
              <Table.Th>App</Table.Th>
              <Table.Th>Type</Table.Th>
              <Table.Th>Regions</Table.Th>
              <Table.Th>State</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {envs.map((env) => (
              <Table.Tr key={env.env_uid}>
                <Table.Td>{env.env_uid}</Table.Td>
                <Table.Td>{env.app_ref}</Table.Td>
                <Table.Td>{env.type_ref}</Table.Td>
                <Table.Td>{env.regions.join(", ")}</Table.Td>
                <Table.Td>
                  <Badge variant="dot" color={ENV_COLORS[env.state]}>{env.state}</Badge>
                </Table.Td>
                <Table.Td>
                  <Group gap="xs" justify="end">
                    <Button size="compact-xs" variant="default" onClick={() => void handleEnvAction(env.env_uid, "verify")}>Verify</Button>
                    <Button size="compact-xs" variant="default" onClick={() => void handleEnvAction(env.env_uid, "drift")}>Drift</Button>
                    <Button size="compact-xs" variant="light" color="red" onClick={() => void handleEnvAction(env.env_uid, "retire")}>Retire</Button>
                  </Group>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {!envs.length && <Text size="sm" c="dimmed">No environments registered yet.</Text>}
      <Fieldset legend="Request cross-environment flow">
        <form onSubmit={(e) => void handleCreateFlow(e)}>
          <Group align="end">
            <RefInput label="Source env" placeholder="env-dev" required value={flowSource} onChange={(e) => setFlowSource(e.currentTarget.value)} />
            <RefInput label="Target env" placeholder="env-stg" required value={flowTarget} onChange={(e) => setFlowTarget(e.currentTarget.value)} />
            <Select
              label="Kind"
              value={flowKind}
              onChange={(v) => setFlowKind((v as FlowKind) || "promotion")}
              data={["promotion", "shared-service", "replication", "read-only-data"]}
            />
            <NumberInput label="TTL (s)" min={60} value={flowTtl} onChange={(v) => setFlowTtl(Number(v) || 3600)} w={110} />
            <Button type="submit" loading={busy}>Request flow</Button>
          </Group>
        </form>
      </Fieldset>
      {flows.length > 0 && (
        <Table.ScrollContainer minWidth={600}>
  <Table striped>
            <Table.Thead>
              <Table.Tr><Table.Th>Flow ID</Table.Th><Table.Th>Source → Target</Table.Th><Table.Th>Kind</Table.Th><Table.Th>State</Table.Th><Table.Th /></Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {flows.map((fl) => (
                <Table.Tr key={fl.id}>
                  <Table.Td>{fl.id}</Table.Td>
                  <Table.Td>{fl.source_env} → {fl.target_env}</Table.Td>
                  <Table.Td>{fl.kind}</Table.Td>
                  <Table.Td><Badge variant="light">{fl.state}</Badge></Table.Td>
                  <Table.Td>
                    <Button size="compact-xs" variant="light" color="red" onClick={() => void api.revokeFlow(token, fl.id).then(() => load())}>Revoke</Button>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
      {projects.length > 0 && (
        <Text size="xs" c="dimmed">Onboarded GCP projects: {projects.map((p) => `${p.gcpProjectId} (${p.status})`).join(", ")}</Text>
      )}
    </Stack>
  );
}
