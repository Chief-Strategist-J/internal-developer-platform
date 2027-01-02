"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Code, Grid, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { FIELD_RULES } from "../../../shared/field-rules";
import { AppButton } from "../../../shared/ui/action-button";
import { AppAutocomplete, AppNumberInput, AppSelect, AppTagsInput, AppTextInput } from "../../../shared/ui/inputs";
import { listRows } from "../../../shared/backend-lists";
import { authHeaders } from "../../../shared/utils.live";
import { fetchAllPages } from "../../../shared/utils.pages";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import {
  CrossEnvFlowModel,
  EnvironmentClassModel,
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
import { PreviewEdgeSettingsForm } from "./preview-edge-settings";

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

const FLOW_STATE_COLOR: Readonly<Record<string, string>> = {
  ACTIVE: THEME_STATUS_COLOR.ok,
  APPROVED: THEME_STATUS_COLOR.ok,
  REQUESTED: THEME_STATUS_COLOR.active,
  PENDING_APPROVAL: THEME_STATUS_COLOR.pending,
  REVOKED: THEME_STATUS_COLOR.neutral,
  DENIED: THEME_STATUS_COLOR.danger,
  REJECTED: THEME_STATUS_COLOR.danger,
  FAILED: THEME_STATUS_COLOR.danger,
  EXPIRED: THEME_STATUS_COLOR.warn
};

export function EnvironmentManagementViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new EnvironmentManagementHttpAdapter(baseUrl), [baseUrl]);
  const [envs, setEnvs] = useState<readonly EnvironmentModel[]>([]);
  const [envClasses, setEnvClasses] = useState<readonly EnvironmentClassModel[]>([]);
  const [envTypes, setEnvTypes] = useState<readonly EnvironmentTypeModel[]>([]);
  const [flows, setFlows] = useState<readonly CrossEnvFlowModel[]>([]);
  const [projects, setProjects] = useState<readonly TenantProjectModel[]>([]);
  const [planResult, setPlanResult] = useState<EnvironmentPlanModel | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [regionError, setRegionError] = useState<string | undefined>(undefined);
  const [busy, setBusy] = useState(false);

  const [tenantRef, setTenantRef] = useState(() => extractTenantFromToken(token));
  const [appRef, setAppRef] = useState("");
  const [typeRef, setTypeRef] = useState("");
  const [mode, setMode] = useState<EnvironmentMode>("create");
  const [selectedRegions, setSelectedRegions] = useState<string[]>([]);
  const [prRef, setPrRef] = useState("");
  const [previewTtl, setPreviewTtl] = useState<number | null>(null);

  const [flowSource, setFlowSource] = useState("");
  const [flowTarget, setFlowTarget] = useState("");
  const [flowKind, setFlowKind] = useState<FlowKind>("promotion");
  const [flowTtl, setFlowTtl] = useState(3600);

  const [gcpProjectId, setGcpProjectId] = useState("");
  const [parentResource, setParentResource] = useState("");
  const [billingAccountId, setBillingAccountId] = useState("");
  const [cloudProjects, setCloudProjects] = useState<string[] | null>(null);
  const [flowServices, setFlowServices] = useState<string[]>([]);
  const [flowMethods, setFlowMethods] = useState<string[]>([]);
  const [flowIdentities, setFlowIdentities] = useState<string[]>([]);
  const [onboardingMode, setOnboardingMode] = useState<OnboardingMode>("CREATE_NEW");

  useEffect(() => {
    const derived = extractTenantFromToken(token);
    if (derived) setTenantRef(derived);
  }, [token]);

  // null until read: the missing-cloud notice must not flash, nor show when the list cannot be read.
  useEffect(() => {
    if (!token) return;
    void fetchAllPages("/api/v1/cloud-connections", { headers: authHeaders(token), cache: "no-store" })
      .then(({ response, body }) => {
        if (!response.ok) return;
        const rows = listRows(body).map((row) => row["identity"] as { projectId?: string } | undefined);
        setCloudProjects([...new Set(rows.map((identity) => identity?.projectId ?? "").filter(Boolean))]);
      })
      .catch(() => setCloudProjects(null));
  }, [token]);

  // Prefill from what already exists: the last flow of this pair, else the two environments themselves.
  useEffect(() => {
    const previous = flows.find((f) => f.source_env === flowSource && f.target_env === flowTarget);
    const source = envs.find((e) => e.env_uid === flowSource);
    const target = envs.find((e) => e.env_uid === flowTarget);
    setFlowServices(previous ? [...previous.services] : target ? [target.app_ref] : []);
    setFlowMethods(previous ? [...previous.methods] : []);
    setFlowIdentities(previous ? [...previous.identities] : Object.values(source?.identities ?? {}));
  }, [flowSource, flowTarget, flows, envs]);

  const load = useCallback(async () => {
    if (!token) {
      setEnvs([]);
      setEnvClasses([]);
      setEnvTypes([]);
      setFlows([]);
      setProjects([]);
      return;
    }
    const [eRes, cRes, tRes, fRes, pRes] = await Promise.all([
      api.listEnvironments(token),
      api.listEnvClasses(token),
      api.listEnvTypes(token),
      api.listFlows(token),
      api.listProjects(token)
    ]);
    if (eRes.success) setEnvs(eRes.data);
    if (cRes.success) setEnvClasses(cRes.data);
    if (tRes.success) {
      setEnvTypes(tRes.data);
      const firstType = tRes.data[0];
      if (firstType) {
        setTypeRef((current) => current || firstType.id);
        const cls = cRes.success ? cRes.data.find((c) => c.id === firstType.class_ref) : undefined;
        if (cls?.allowed_regions.length) {
          setSelectedRegions((current) => (current.length ? current : [cls.allowed_regions[0]!]));
        }
      }
    }
    if (fRes.success) setFlows(fRes.data);
    if (pRes.success) setProjects(pRes.data);
    const failed = [eRes, cRes, tRes, fRes, pRes].find((r) => !r.success);
    if (failed && !failed.success) {
      setNotice({ ok: false, text: failed.error.message });
    }
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const activeEnvType = envTypes.find((t) => t.id === typeRef);
  const activeEnvClass = activeEnvType ? envClasses.find((c) => c.id === activeEnvType.class_ref) : undefined;
  const allowedRegions = activeEnvClass
    ? [...activeEnvClass.allowed_regions]
    : [...new Set(envClasses.flatMap((c) => c.allowed_regions))];

  const envOptions = envs.map((env) => ({ value: env.env_uid, label: `${env.app_ref} · ${env.type_ref} (${env.env_uid})` }));

  const buildEnvInput = () => ({
    tenant_ref: tenantRef.trim(),
    app_ref: appRef.trim(),
    type_ref: typeRef.trim(),
    mode,
    regions: selectedRegions
  });

  const handlePlan = async () => {
    setRegionError(undefined);
    setBusy(true);
    const res = await api.planEnvironment(token, buildEnvInput());
    setBusy(false);
    if (!res.success) {
      if (/region/i.test(res.error.message)) setRegionError(res.error.message);
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setPlanResult(res.data);
    setNotice({ ok: true, text: `Plan ready (${res.data.cost_band}).` });
  };

  const handleCreateEnv = async (e: React.FormEvent) => {
    e.preventDefault();
    setRegionError(undefined);
    setBusy(true);
    const res = await api.createEnvironment(token, buildEnvInput());
    setBusy(false);
    if (!res.success) {
      if (/region/i.test(res.error.message)) setRegionError(res.error.message);
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setAppRef("");
    setPlanResult(null);
    setNotice({ ok: true, text: `Environment ${res.data.env_uid} accepted (${res.data.state}).` });
    await load();
  };

  const handleCreatePreview = async () => {
    if (previewTtl === null) return;
    setBusy(true);
    const res = await api.createPreview(token, { tenant_ref: tenantRef.trim(), app_ref: appRef.trim(), pr_ref: prRef.trim(), type_ref: typeRef.trim(), ttl_seconds: previewTtl });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setPrRef("");
    setNotice({ ok: true, text: `Preview ${res.data.env_uid} accepted (${res.data.state}). It is removed after ${new Date(res.data.reap_at).toLocaleString()}.` });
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
    if (!flowServices.length || !flowMethods.length || !flowIdentities.length) {
      setNotice({ ok: false, text: "Name at least one service, method and identity for the flow." });
      return;
    }
    setBusy(true);
    const res = await api.createFlow(token, {
      source_env: flowSource.trim(),
      target_env: flowTarget.trim(),
      kind: flowKind,
      services: flowServices,
      methods: flowMethods,
      identities: flowIdentities,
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
      parentResource: parentResource.trim() || undefined,
      billingAccountId: billingAccountId.trim() || undefined,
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
    return <SignInRequired title="Sign in to manage environments" onSignIn={onSignIn} />;
  }

  return (
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      {cloudProjects?.length === 0 && (
        <Alert color={THEME_STATUS_COLOR.pending} title="No Google Cloud connection">
          Environments cannot be created or adopted without Google Cloud. Add a cloud connection under Infrastructure, then set the folder and perimeter on the environment category and the billing account in the onboarding form below. A local setup with no cloud stays in this state.
        </Alert>
      )}
      <PreviewEdgeSettingsForm api={api} token={token} />
      <SimpleGrid cols={{ base: 1, lg: 2 }} spacing={16} verticalSpacing={16}>
        <Paper withBorder p={16} w="100%" h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Plan or create environment" />
            <form onSubmit={(e) => void handleCreateEnv(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
              <Stack gap={16} style={{ flex: 1 }}>
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={16} verticalSpacing={16}>
                  <RefInput label="Tenant ref" description="Tenant owning the provisioned environment" required value={tenantRef} onChange={(e) => setTenantRef(e.currentTarget.value)} />
                  <RefInput clearable label="Application reference" description="Application identifier deployed into this environment" required {...FIELD_RULES.appRef} value={appRef} onChange={(e) => setAppRef(e.currentTarget.value)} />
                  <AppSelect
                    searchable
                    clearable={false}
                    label="Environment type"
                    description={
                      activeEnvClass
                        ? `Class: ${activeEnvClass.name} (${activeEnvClass.id})`
                        : "Environment class template defining guardrails and quotas"
                    }
                    data={envTypes.map((t) => ({
                      value: t.id,
                      label: t.name && t.name !== t.id ? `${t.name} (${t.id})` : t.id
                    }))}
                    emptyMessage="No environment types registered yet"
                    required
                    value={typeRef || null}
                    onChange={(v) => {
                      const nextId = v ?? "";
                      setTypeRef(nextId);
                      setRegionError(undefined);
                      const nextType = envTypes.find((t) => t.id === nextId);
                      const nextClass = nextType ? envClasses.find((c) => c.id === nextType.class_ref) : undefined;
                      if (nextClass?.allowed_regions.length) {
                        const filtered = selectedRegions.filter((r) => (nextClass.allowed_regions ?? []).includes(r));
                        setSelectedRegions(filtered.length > 0 ? filtered : [nextClass.allowed_regions[0]!]);
                      }
                    }}
                  />
                  <AppSelect
                    searchable
                    label="Mode"
                    description="Provision a new environment or adopt an existing one"
                    value={mode}
                    onChange={(v) => setMode((v as EnvironmentMode) || "create")}
                    data={[
                      { value: "create", label: "Create new" },
                      { value: "adopt", label: "Adopt existing" }
                    ]}
                  />
                </SimpleGrid>
                <AppTagsInput
                  clearable
                  label="Allowed regions"
                  description={
                    allowedRegions.length > 0
                      ? `Permitted by ${activeEnvClass?.name ?? "class"}: ${allowedRegions.join(", ")}`
                      : "Select cloud regions permitted by the selected environment class"
                  }
                  placeholder={allowedRegions.length > 0 ? "Select permitted cloud regions" : "Type region and press Enter"}
                  data={allowedRegions}
                  error={regionError}
                  required
                  value={selectedRegions}
                  onChange={(next) => {
                    setSelectedRegions(next);
                    setRegionError(undefined);
                  }}
                />
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={16} verticalSpacing={16}>
                  <AppTextInput clearable label="Pull request reference" description="For a preview of one change, such as pr-42" value={prRef} onChange={(e) => setPrRef(e.currentTarget.value)} />
                  <AppNumberInput label="Preview lifetime (seconds)" description="The preview is removed after this time" min={1} allowDecimal={false} value={previewTtl ?? ""} onChange={(v) => setPreviewTtl(typeof v === "number" ? v : null)} />
                </SimpleGrid>
                <Group wrap="wrap" gap={8} justify="flex-end" mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                  <AppButton type="button" intent="secondary" loading={busy} disabled={!appRef.trim() || !typeRef || !prRef.trim() || previewTtl === null} onClick={() => void handleCreatePreview()}>Create preview</AppButton>
                  <AppButton type="button" intent="secondary" loading={busy} onClick={() => void handlePlan()}>Dry-run plan</AppButton>
                  <AppButton type="submit" loading={busy}>Create environment</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
        <Paper withBorder p={16} w="100%" h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Onboard Google Cloud project" />
            <form onSubmit={(e) => void handleInitProject(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
              <Stack gap={16} style={{ flex: 1 }}>
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={16} verticalSpacing={16}>
                  <AppAutocomplete clearable label="Google Cloud project ID" description="Cloud project identifier bound to this tenant" required data={cloudProjects ?? []} value={gcpProjectId} onChange={setGcpProjectId} />
                  <AppTextInput clearable label="Parent folder or organization" description="For a new project, such as folders/123456789" value={parentResource} onChange={(e) => setParentResource(e.currentTarget.value)} />
                  <AppTextInput clearable label="Billing account ID" description="Environments of this tenant are billed to it" required={onboardingMode === "CREATE_NEW"} value={billingAccountId} onChange={(e) => setBillingAccountId(e.currentTarget.value)} />
                  <AppSelect
                    searchable
                    label="Onboarding mode"
                    description="Create a fresh cloud project or attach an existing one"
                    value={onboardingMode}
                    onChange={(v) => setOnboardingMode((v as OnboardingMode) || "CREATE_NEW")}
                    data={[
                      { value: "CREATE_NEW", label: "Create new project" },
                      { value: "ATTACH_EXISTING", label: "Attach existing project" }
                    ]}
                  />
                </SimpleGrid>
                <Group justify="flex-end" gap={8} mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                  <AppButton type="submit" intent="secondary" loading={busy}>Initialize project</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
      </SimpleGrid>
      {planResult && (
        <Alert color={THEME_STATUS_COLOR.active} title={`Environment plan (${planResult.cost_band})`} withCloseButton onClose={() => setPlanResult(null)}>
          <Text size="sm">Class: {planResult.class_ref} · Regions: {(planResult.regions ?? []).join(", ")}</Text>
        </Alert>
      )}
      <Paper withBorder p={16} w="100%">
        <Stack gap={8}>
          <SectionHeader
            title="Environments"
            count={envs.length}
            actions={<AppButton intent="secondary" compact loading={busy} onClick={() => void load()}>Refresh</AppButton>}
          />
          <Table.ScrollContainer minWidth={720}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Environment UID</Table.Th>
                  <Table.Th>Application</Table.Th>
                  <Table.Th>Type</Table.Th>
                  <Table.Th>Regions</Table.Th>
                  <Table.Th>State</Table.Th>
                  <Table.Th ta="right">Actions</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {envs.map((env) => (
                  <Table.Tr key={env.env_uid}>
                    <Table.Td><Code className="tabular-nums">{env.env_uid}</Code></Table.Td>
                    <Table.Td>{env.app_ref}</Table.Td>
                    <Table.Td>{env.type_ref}</Table.Td>
                    <Table.Td>{(env.regions ?? []).join(", ")}</Table.Td>
                    <Table.Td>
                      <Badge size="xs" variant="dot" color={ENV_COLORS[env.state]}>{env.state}</Badge>
                      {env.audit_findings?.length ? <Text size="xs" c="dimmed">{env.audit_findings.join(", ")}</Text> : null}
                    </Table.Td>
                    <Table.Td ta="right">
                      <Group gap={8} justify="flex-end" wrap="nowrap">
                        <AppButton compact intent="secondary" onClick={() => void handleEnvAction(env.env_uid, "verify")}>Verify</AppButton>
                        <AppButton compact intent="secondary" onClick={() => void handleEnvAction(env.env_uid, "drift")}>Drift</AppButton>
                        <AppButton
                          compact
                          intent="danger"
                          confirmTitle="Retire environment"
                          confirmMessage={`Retire environment ${env.env_uid}? Workloads and network access will be torn down while retaining snapshots.`}
                          confirmLabel="Retire environment"
                          onClick={() => void handleEnvAction(env.env_uid, "retire")}
                        >
                          Retire
                        </AppButton>
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!envs.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No environments registered yet.</Alert>}
        </Stack>
      </Paper>
      <Paper withBorder p={UI_SPACE.lg} w="100%">
        <Stack gap={UI_SPACE.lg}>
          <SectionHeader title="Request cross-environment flow" />
          <form onSubmit={(e) => void handleCreateFlow(e)}>
            <Stack gap={UI_SPACE.lg}>
              <Grid align="flex-end" gap={UI_SPACE.lg}>
                <Grid.Col span={{ base: 12, sm: 6, md: 3 }}>
                  <AppSelect searchable label="Source environment" description="Environment initiating cross-environment traffic" required data={envOptions} emptyMessage="Create an environment above first" value={flowSource || null} onChange={(v) => setFlowSource(v ?? "")} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 6, md: 3 }}>
                  <AppSelect searchable label="Target environment" description="Destination environment receiving traffic" required data={envOptions} emptyMessage="Create an environment above first" value={flowTarget || null} onChange={(v) => setFlowTarget(v ?? "")} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 6, md: 3 }}>
                  <AppSelect
                    searchable
                    label="Kind"
                    description="Relationship governing allowed access rules"
                    value={flowKind}
                    onChange={(v) => setFlowKind((v as FlowKind) || "promotion")}
                    data={["promotion", "shared-service", "replication", "read-only-data"]}
                  />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 6, md: 3 }}>
                  <AppNumberInput showStepper label="Time to Live (seconds)" description="Duration before the cross-environment grant expires" min={60} value={flowTtl} onChange={(v) => setFlowTtl(Number(v) || 3600)} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, md: 4 }}>
                  <AppTagsInput label="Services" description="Services the source may call" required value={flowServices} onChange={setFlowServices} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, md: 4 }}>
                  <AppTagsInput label="Methods" description="HTTP methods allowed" required data={["GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"]} value={flowMethods} onChange={setFlowMethods} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, md: 4 }}>
                  <AppTagsInput label="Identities" description="Workload identities allowed to call" required value={flowIdentities} onChange={setFlowIdentities} />
                </Grid.Col>
              </Grid>
              <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <AppButton type="submit" loading={busy}>Request flow</AppButton>
              </Group>
            </Stack>
          </form>
        </Stack>
      </Paper>
      {flows.length > 0 && (
        <Paper withBorder p={16} w="100%">
          <Stack gap={8}>
            <SectionHeader title="Cross-environment flows" count={flows.length} />
            <Table.ScrollContainer minWidth={640}>
              <Table>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>Flow ID</Table.Th>
                    <Table.Th>Source → Target</Table.Th>
                    <Table.Th>Kind</Table.Th>
                    <Table.Th>State</Table.Th>
                    <Table.Th ta="right">Actions</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {flows.map((fl) => (
                    <Table.Tr key={fl.id}>
                      <Table.Td><Code className="tabular-nums">{fl.id}</Code></Table.Td>
                      <Table.Td>{fl.source_env} → {fl.target_env}</Table.Td>
                      <Table.Td>{fl.kind}</Table.Td>
                      <Table.Td><Badge size="xs" variant="light" color={FLOW_STATE_COLOR[fl.state.toUpperCase()] ?? THEME_STATUS_COLOR.neutral}>{fl.state}</Badge></Table.Td>
                      <Table.Td ta="right">
                        <AppButton
                          compact
                          intent="danger"
                          confirmTitle="Revoke cross-environment flow"
                          confirmMessage={`Revoke cross-environment flow ${fl.id}? Active connections between ${fl.source_env} and ${fl.target_env} will stop.`}
                          confirmLabel="Revoke flow"
                          onClick={() => void api.revokeFlow(token, fl.id).then(() => load())}
                        >
                          Revoke
                        </AppButton>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          </Stack>
        </Paper>
      )}
      {projects.length > 0 && (
        <Text size="sm" c="dimmed">Onboarded GCP projects: {projects.map((p) => `${p.gcpProjectId} (${p.status})`).join(", ")}</Text>
      )}
    </Stack>
  );
}
