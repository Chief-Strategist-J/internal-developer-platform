"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Code, Collapse, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert, ProblemAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import {
  IaCCostSummaryModel,
  IaCDriftFindingModel,
  IaCFieldError,
  IaCInputSpec,
  IaCModuleModel,
  IaCPlanPreviewModel,
  IaCResourceModel,
  IaCRunModel,
  IaCSavingsModel,
  IaCSettingsModel,
  IaCProblemError,
  InfrastructureAsCodeHttpAdapter
} from "../adapter/infrastructure-as-code.adapter";
import { moduleInputs, placeFieldErrors } from "../models/infrastructure-as-code.model";
import { formatProblemCode } from "../../../shared/errors/problem";
import {
  SourceControlHttpAdapter,
  type Connection,
  type RemoteRepository,
  type Repository,
  type RepositoryDraft
} from "../../source-control-integration/index";
import {
  IAC_SERVICE_REF,
  IaCSourceControlPanel,
  summarizeIaCScmAvailability
} from "./iac-source-control.panel";
import { allPages } from "../../../shared/utils.pages";

export * from "./iac-source-control.panel";

function runBadgeColor(status: string): string {
  if (status === "SUCCEEDED") return "green";
  if (status === "FAILED" || status === "BLOCKED") return "red";
  if (status === "AWAITING_APPROVAL") return "yellow";
  if (status === "CANCELLED") return "gray";
  return "olive";
}

export function InfrastructureAsCodeViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new InfrastructureAsCodeHttpAdapter(baseUrl), [baseUrl]);
  const scmApi = useMemo(() => new SourceControlHttpAdapter(baseUrl), [baseUrl]);
  const [modules, setModules] = useState<readonly IaCModuleModel[]>([]);
  const [runs, setRuns] = useState<readonly IaCRunModel[]>([]);
  const [resources, setResources] = useState<readonly IaCResourceModel[]>([]);
  const [cost, setCost] = useState<IaCCostSummaryModel | null>(null);
  const [savings, setSavings] = useState<readonly IaCSavingsModel[]>([]);
  const [drift, setDrift] = useState<readonly IaCDriftFindingModel[]>([]);
  const [settings, setSettings] = useState<IaCSettingsModel | null>(null);
  const [preview, setPreview] = useState<IaCPlanPreviewModel | null>(null);
  const [scmConnections, setScmConnections] = useState<readonly Connection[]>([]);
  const [iacRepos, setIacRepos] = useState<readonly Repository[]>([]);
  const [remoteRepos, setRemoteRepos] = useState<readonly RemoteRepository[]>([]);
  const [scmBusy, setScmBusy] = useState(false);
  const [loadingRemote, setLoadingRemote] = useState(false);
  const [scmLoadError, setScmLoadError] = useState("");
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [cloud, setCloud] = useState("");
  const [env, setEnv] = useState("");
  const [moduleKey, setModuleKey] = useState("");
  const [inputValues, setInputValues] = useState<Record<string, string>>({});
  const [fieldErrors, setFieldErrors] = useState<readonly IaCFieldError[]>([]);
  const [showOptional, setShowOptional] = useState(false);
  const [budgetUsd, setBudgetUsd] = useState(5000);
  const [thresholdUsd, setThresholdUsd] = useState(500);

  const loadScm = useCallback(async (showVerifyNotice = false) => {
    if (!token) {
      setScmConnections([]);
      setIacRepos([]);
      setRemoteRepos([]);
      setScmLoadError("");
      return;
    }
    setScmBusy(true);
    const [connRes, repoRes] = await Promise.all([
      scmApi.connections(token),
      allPages((cursor) => scmApi.repositoriesPage(token, { serviceRef: IAC_SERVICE_REF, cursor, limit: 100 }))
    ]);
    setScmBusy(false);
    const nextConns = connRes.success ? connRes.data : [];
    const nextRepos = repoRes.success ? repoRes.data.items : [];
    if (connRes.success) setScmConnections(nextConns);
    if (repoRes.success) setIacRepos(nextRepos);
    const scmErr = !connRes.success ? connRes.error.message : !repoRes.success ? repoRes.error.message : "";
    setScmLoadError(scmErr);
    if (showVerifyNotice) {
      if (scmErr) {
        setNotice({ ok: false, text: scmErr });
        return;
      }
      const summary = summarizeIaCScmAvailability(nextConns, nextRepos);
      setNotice({
        ok: summary.activeConnections.length > 0,
        text: `Verified source control: GitHub ${summary.githubActive ? "active" : "not active"}, GitLab ${summary.gitlabActive ? "active" : "not active"}, ${summary.activeIacRepositories.length} active IaC repository(s).`
      });
    }
  }, [scmApi, token]);

  const load = useCallback(async () => {
    if (!token) {
      setModules([]);
      setRuns([]);
      setResources([]);
      setCost(null);
      setSavings([]);
      setDrift([]);
      setSettings(null);
      setScmConnections([]);
      setIacRepos([]);
      setRemoteRepos([]);
      return;
    }
    const [mRes, rRes, resRes, cRes, savRes, dRes, setRes] = await Promise.all([
      api.listModules(token),
      api.listRuns(token),
      api.listResources(token),
      api.getCostSummary(token),
      api.listSavings(token),
      api.listDrift(token),
      api.getSettings(token),
      loadScm(false)
    ]);
    if (mRes.success) {
      setModules(mRes.data);
      // Chosen for the person only when it is the only possible answer.
      const firstMod = mRes.data.length === 1 ? mRes.data[0] : undefined;
      if (firstMod) setModuleKey((current) => current || `${firstMod.name}@${firstMod.version}`);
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
  }, [api, token, loadScm]);

  const handleSelectScmConnection = useCallback(async (connectionId: string) => {
    const conn = scmConnections.find((c) => c.publicId === connectionId);
    if (!token || !conn || conn.state !== "ACTIVE" || conn.providerType !== "github") {
      setRemoteRepos([]);
      return;
    }
    setLoadingRemote(true);
    const res = await allPages((cursor) => scmApi.remoteRepositoriesPage(token, connectionId, { cursor, limit: 100 }));
    setLoadingRemote(false);
    setRemoteRepos(res.success ? res.data.items : []);
  }, [scmApi, scmConnections, token]);

  const handleRegisterIaCRepo = useCallback(async (draft: RepositoryDraft): Promise<boolean> => {
    setScmBusy(true);
    const res = await scmApi.registerRepository(token, draft);
    setScmBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return false;
    }
    setNotice({
      ok: true,
      text: `Registered ${res.data.owner}/${res.data.name} for ${IAC_SERVICE_REF} (${res.data.purposes.join(", ")}).`
    });
    await loadScm(false);
    return true;
  }, [loadScm, scmApi, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const selected = modules.find((m) => `${m.name}@${m.version}` === moduleKey);
  const specs = selected?.inputs ?? [];
  const clouds = selected?.clouds ?? [];
  const cloudValue = clouds.includes(cloud) ? cloud : clouds.length === 1 ? clouds[0]! : "";
  const { byPointer, unmatched } = placeFieldErrors(fieldErrors, ["/cloud", "/env", "/module", ...specs.map((i) => `/inputs/${i.Name}`)]);
  const optional = specs.filter((i) => !i.Required);
  const optionalOpen = showOptional || optional.some((i) => byPointer[`/inputs/${i.Name}`]);

  const buildRequest = () => ({
    cloud: cloudValue,
    env: env.trim(),
    module: selected?.name ?? "",
    version: selected?.version ?? "",
    inputs: moduleInputs(specs, inputValues)
  });

  const showFailure = (error: Error) => {
    setFieldErrors(error instanceof IaCProblemError ? error.fields : []);
    setNotice({ ok: false, text: error.message });
  };

  const handlePlanPreview = async () => {
    setBusy(true);
    setFieldErrors([]);
    const res = await api.planPreview(token, buildRequest());
    setBusy(false);
    if (!res.success) {
      showFailure(res.error);
      return;
    }
    setPreview(res.data);
    setNotice({ ok: res.data.policy.pass, text: `Plan ${res.data.plan.hash}: +${res.data.plan.add} ~${res.data.plan.change} -${res.data.plan.destroy} ($${res.data.cost.monthlyDelta}/mo delta)` });
  };

  const handleCreateRun = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setFieldErrors([]);
    const res = await api.createRun(token, buildRequest());
    setBusy(false);
    if (!res.success) {
      showFailure(res.error);
      return;
    }
    setPreview(null);
    setNotice({ ok: true, text: `IaC run ${res.data.id} queued (${res.data.status}).` });
    await load();
  };

  const inputField = (spec: IaCInputSpec) => {
    const common = {
      key: spec.Name,
      label: formatProblemCode(spec.Name),
      required: spec.Required,
      error: byPointer[`/inputs/${spec.Name}`],
      value: inputValues[spec.Name] ?? ""
    };
    const set = (value: string) => setInputValues((current) => ({ ...current, [spec.Name]: value }));
    const choices = spec.Type === "bool" ? ["true", "false"] : spec.Enum;
    if (choices?.length) {
      const { key, value, ...rest } = common;
      return <AppSelect key={key} {...rest} clearable value={value || null} onChange={(v) => set(v ?? "")} data={[...choices]} />;
    }
    const { key, ...rest } = common;
    if (spec.Type === "int") return <AppNumberInput key={key} {...rest} allowDecimal={false} onChange={(v) => set(String(v))} />;
    return <AppTextInput key={key} {...rest} clearable onChange={(e) => set(e.currentTarget.value)} />;
  };

  // A refused row action is shown; the list is read again either way.
  const act = async (work: Promise<{ success: boolean; error?: Error }>) => {
    setBusy(true);
    const res = await work;
    await load();
    setBusy(false);
    if (!res.success) setNotice({ ok: false, text: res.error?.message ?? "The action was refused." });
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
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      {settings?.setup?.length ? (
        <Alert color="orange" title="Not configured: infrastructure runs cannot complete">
          <Stack gap={4}>{settings.setup.map((gap) => <Text key={gap} size="sm">{gap}</Text>)}</Stack>
        </Alert>
      ) : null}
      {cost && (
        <Alert color={cost.warning ? "orange" : "olive"} title="Tenant Infrastructure as Code cost posture">
          <Group wrap="wrap" gap={16}>
            <Text size="sm" className="tabular-nums">Estimated monthly: <b>${cost.estimatedMonthlyUsd.toFixed(2)}</b></Text>
            <Text size="sm" className="tabular-nums">Budget: <b>${cost.budgetUsd.toFixed(2)}</b></Text>
            <Text size="sm" className="tabular-nums">Headroom: <b>${cost.headroomUsd.toFixed(2)}</b></Text>
            {cost.warning && <Badge size="xs" color="orange">Budget warning</Badge>}
          </Group>
        </Alert>
      )}
      <IaCSourceControlPanel
        connections={scmConnections}
        iacRepos={iacRepos}
        remoteRepos={remoteRepos}
        busy={scmBusy}
        loadingRemote={loadingRemote}
        loadError={scmLoadError}
        onVerify={() => void loadScm(true)}
        onSelectConnection={(id) => void handleSelectScmConnection(id)}
        onRegister={handleRegisterIaCRepo}
      />
      <SimpleGrid cols={{ base: 1, lg: 2 }} spacing={16} verticalSpacing={16}>
        <Paper withBorder p={16} w="100%" h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Plan & request infrastructure run" />
            <form onSubmit={(e) => void handleCreateRun(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
              <Stack gap={16} style={{ flex: 1 }}>
                <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing={16} verticalSpacing={16}>
                  <AppSelect
                    label="Module"
                    description="Approved infrastructure module from the catalog"
                    searchable
                    required
                    placeholder="Select module"
                    error={byPointer["/module"]}
                    value={moduleKey || null}
                    onChange={(v) => {
                      setModuleKey(v ?? "");
                      setInputValues({});
                      setFieldErrors([]);
                    }}
                    data={modules.map((m) => ({ value: `${m.name}@${m.version}`, label: `${m.name} (${m.version})` }))}
                  />
                  <AppSelect label="Cloud" description="Target cloud provider for the infrastructure module" required error={byPointer["/cloud"]} value={cloudValue || null} onChange={(v) => setCloud(v ?? "")} data={[...clouds]} />
                  <RefInput label="Environment" description="Target environment receiving the provisioned resources" required error={byPointer["/env"]} value={env} onChange={(e) => setEnv(e.currentTarget.value)} />
                  {specs.filter((i) => i.Required).map(inputField)}
                </SimpleGrid>
                {optional.length > 0 && (
                  <Stack gap={8}>
                    <Group>
                      <AppButton type="button" intent="secondary" compact aria-expanded={optionalOpen} onClick={() => setShowOptional(!optionalOpen)}>
                        {optionalOpen ? "Hide" : "Show"} optional settings ({optional.length})
                      </AppButton>
                    </Group>
                    <Collapse expanded={optionalOpen}>
                      <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing={16} verticalSpacing={16}>
                        {optional.map(inputField)}
                      </SimpleGrid>
                    </Collapse>
                  </Stack>
                )}
                {unmatched.length > 0 && (
                  <ProblemAlert
                    problem={{
                      title: "Request rejected",
                      detail: unmatched.map((e) => `${e.pointer}: ${e.detail}`).join(" · ")
                    }}
                  />
                )}
                <Group wrap="wrap" gap={8} justify="flex-end" mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                  <AppButton type="button" intent="secondary" loading={busy} onClick={() => void handlePlanPreview()}>Preview plan</AppButton>
                  <AppButton type="submit" loading={busy}>Create run</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
        <Paper withBorder p={16} w="100%" h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Budget & approval threshold settings" />
            <form onSubmit={(e) => void handleSaveSettings(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
              <Stack gap={16} style={{ flex: 1 }}>
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={16} verticalSpacing={16}>
                  <AppNumberInput showStepper label="Monthly budget (United States Dollars)" description="Soft monthly spend ceiling triggering cost alerts" min={0} value={budgetUsd} onChange={(v) => setBudgetUsd(Number(v) || 0)} />
                  <AppNumberInput showStepper label="Approval threshold (United States Dollars)" description="Monthly cost delta above which operator approval is required" min={0} value={thresholdUsd} onChange={(v) => setThresholdUsd(Number(v) || 0)} />
                </SimpleGrid>
                <Group justify="flex-end" gap={8} mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                  <AppButton type="submit" intent="secondary" loading={busy} disabled={!settings}>Save settings</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
      </SimpleGrid>
      {preview && (
        <Alert color={preview.policy.pass ? "olive" : "red"} title={`Plan preview (${preview.changeClass})`} withCloseButton onClose={() => setPreview(null)}>
          <Text size="sm" className="tabular-nums">Add: {preview.plan.add} · Change: {preview.plan.change} · Destroy: {preview.plan.destroy} · Policy pass: {preview.policy.pass ? "Yes" : "No"}</Text>
        </Alert>
      )}
      <Paper withBorder p={16} w="100%">
        <Stack gap={8}>
          <SectionHeader
            title="Infrastructure as Code runs"
            count={runs.length}
            actions={<AppButton intent="secondary" compact loading={busy} onClick={() => void load()}>Refresh</AppButton>}
          />
          <Table.ScrollContainer minWidth={720}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Run ID</Table.Th>
                  <Table.Th>Module</Table.Th>
                  <Table.Th>Target</Table.Th>
                  <Table.Th>Status</Table.Th>
                  <Table.Th ta="right">Delta</Table.Th>
                  <Table.Th ta="right">Actions</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {runs.map((r) => (
                  <Table.Tr key={r.id}>
                    <Table.Td><Code className="tabular-nums">{r.id}</Code></Table.Td>
                    <Table.Td>{r.module}@{r.moduleVersion}</Table.Td>
                    <Table.Td>{r.cloud} / {r.env}</Table.Td>
                    <Table.Td><Badge size="xs" variant="dot" color={runBadgeColor(r.status)}>{r.status}</Badge></Table.Td>
                    <Table.Td ta="right" className="tabular-nums" style={{ whiteSpace: "nowrap" }}>${r.cost.monthlyDelta.toFixed(2)}/mo</Table.Td>
                    <Table.Td ta="right">
                      <Group gap={8} justify="flex-end" wrap="nowrap">
                        {r.status === "AWAITING_APPROVAL" && r.planHash && (
                          <AppButton compact loading={busy} color="green" onClick={() => void act(api.approveRun(token, r.id, r.planHash ?? ""))}>Approve</AppButton>
                        )}
                        {(r.status === "AWAITING_APPROVAL" || r.status === "PLANNING" || r.status === "REQUESTED") && (
                          <AppButton confirmMessage="Cancel this infrastructure run?" loading={busy} compact intent="danger" onClick={() => void act(api.cancelRun(token, r.id, "Cancelled by operator"))}>Cancel</AppButton>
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
        <Paper withBorder p={16} w="100%">
          <Stack gap={8}>
            <SectionHeader title="Managed resources" count={resources.length} />
            <Table.ScrollContainer minWidth={640}>
              <Table>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>Resource ID</Table.Th>
                    <Table.Th>Module</Table.Th>
                    <Table.Th>Cloud / Env</Table.Th>
                    <Table.Th ta="right">Monthly</Table.Th>
                    <Table.Th>Status</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {resources.map((res) => (
                    <Table.Tr key={res.id}>
                      <Table.Td><Code className="tabular-nums">{res.id}</Code></Table.Td>
                      <Table.Td>{res.module}</Table.Td>
                      <Table.Td>{res.cloud} / {res.env}</Table.Td>
                      <Table.Td ta="right" className="tabular-nums">${res.monthlyUsd.toFixed(2)}</Table.Td>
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
        <Group wrap="wrap" gap={16}>
          {savings.map((s) => (
            <Alert key={s.id} color="green" title={`Saving ${s.kind}: $${s.estimatedMonthlySaving}/mo`}>
              <AppButton compact loading={busy} onClick={() => void act(api.acceptSavings(token, s.id))}>Accept saving</AppButton>
            </Alert>
          ))}
        </Group>
      )}
      {drift.length > 0 && (
        <Group wrap="wrap" gap={16}>
          {drift.map((d) => (
            <Alert key={d.id} color={d.securityRelevant ? "red" : "orange"} title={`Drift: ${d.address} (${d.kind})`}>
              <Group gap={8} wrap="wrap">
                <AppButton compact loading={busy} intent="secondary" onClick={() => void act(api.resolveDrift(token, d.id, "codify"))}>Codify</AppButton>
                <AppButton compact loading={busy} intent="secondary" onClick={() => void act(api.resolveDrift(token, d.id, "revert"))}>Revert</AppButton>
              </Group>
            </Alert>
          ))}
        </Group>
      )}
    </Stack>
  );
}
