"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Alert, Fieldset, Group, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import { IconAlertTriangle, IconChevronLeft, IconChevronRight } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { FIELD_RULES } from "../../../shared/field-rules";
import { ClusterSelect } from "../../../shared/ui/cluster-select";
import { AppAutocomplete, AppCheckbox, AppSelect, AppTextInput, AppTextarea } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { useAppSources, type Choices } from "./app-sources";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { applicationBody, deploymentBody, environmentBody, type AppEnvironmentRow, type AppSummary, type FormValues } from "../models/deployment-orchestrator.app-deployment.model";
import { PickList, StepHeader } from "./app-deployment-steps";
import { word } from "../../../shared/utils.plain";

type Kind = "text" | "lines" | readonly string[];
type Field = readonly [key: string, label: string, kind?: Kind, required?: boolean];

const APP_FIELDS: Field[] = [["name", "Application name", "text", true], ["displayName", "Display name"], ["description", "Description"], ["ownerTeam", "Owner team"], ["repositoryId", "Repository"], ["branch", "Branch"], ["dockerfilePath", "Dockerfile path"], ["contextDir", "Build context folder"], ["imageRepository", "Image repository"], ["registryId", "Registry"]];
const ENV_FIELDS: Field[] = [["name", "Environment name", "text", true], ["targetType", "Runs on", ["KUBERNETES", "DOCKER"], true]];
const TARGET_FIELDS: Record<string, Field[]> = { KUBERNETES: [["clusterId", "Cluster", "text", true], ["namespace", "Namespace", "text", true]], DOCKER: [["hostId", "Docker host", "text", true]] };
const NETWORK_FIELDS: Field[] = [["domainId", "Verified domain"], ["path", "URL path (starts with /, needs a domain)"], ["gatewayId", "Gateway (needs a domain)"]];
const DEPLOY_FIELDS: Field[] = [
  ["repository", "Image repository", "text", true], ["digest", "Image digest (sha256:...)"], ["tag", "Image tag"], ["replicas", "Replicas", "text", true],
  ["strategy", "Strategy", ["ROLLING", "RECREATE"], true], ["ports", "Ports, one per line (web:8080/TCP)", "lines"], ["cpu", "CPU (500m or 2)"], ["memory", "Memory (512Mi)"],
  ["healthType", "Health check", ["HTTP", "TCP", "EXEC"]], ["healthPath", "Health check path"], ["healthPort", "Health check port"], ["healthCommand", "Health check command, one argument per line", "lines"],
  ["intervalSeconds", "Check every (seconds)"], ["timeoutSeconds", "Check timeout (seconds)"], ["retries", "Failures allowed"], ["startPeriodSeconds", "Start delay (seconds)"],
  ["command", "Start command, one argument per line", "lines"], ["args", "Arguments, one per line", "lines"], ["buildId", "Build ID"], ["reason", "Reason"], ["approvalId", "Approval ID"]
];

const WHOLE_NUMBER = { inputMode: "numeric", pattern: "\\s*[0-9]+\\s*", title: "Enter a whole number." } as const;
/** Checked by the browser before sending, so the message names the field. */
const RULES: Record<string, object> = {
  name: { pattern: "[a-z][a-z0-9\\-]{1,62}", title: "Start with a lowercase letter; 2 to 63 lowercase letters, digits or hyphens." },
  digest: FIELD_RULES.imageDigest, cpu: FIELD_RULES.cpu, memory: FIELD_RULES.memory,
  replicas: WHOLE_NUMBER, healthPort: WHOLE_NUMBER, intervalSeconds: WHOLE_NUMBER, timeoutSeconds: WHOLE_NUMBER, retries: WHOLE_NUMBER, startPeriodSeconds: WHOLE_NUMBER
};

/** Shown first; the other optional fields sit behind "Show optional settings". */
const MAIN_FIELDS = new Set(["name", "repositoryId", "branch", "registryId", "imageRepository", "repository", "digest", "tag", "replicas", "strategy", "ports"]);

function Inputs({ fields, form, set, choices = {}, rules = RULES }: Readonly<{ fields: readonly Field[]; form: FormValues; set: (key: string, value: string) => void; choices?: Choices; rules?: Record<string, object> }>) {
  return (
    <SimpleGrid cols={{ base: 1, sm: 2 }}>
      {fields.map(([key, label, kind = "text", required]) => {
        const choice = choices[key];
        if (key === "clusterId") return <ClusterSelect key={key} required={required} value={form[key] ?? ""} onChange={(v) => set(key, v)} />;
        if (choice?.strict) return <AppSelect key={key} label={label} required={required} searchable clearable={!required} nothingFoundMessage={choice.empty} data={choice.options} value={form[key] || null} onChange={(v) => set(key, v ?? "")} />;
        if (choice) return <AppAutocomplete key={key} label={label} required={required} clearable data={choice.options.map((o) => o.value)} value={form[key] ?? ""} onChange={(v) => set(key, v)} />;
        if (typeof kind !== "string") return <AppSelect key={key} label={label} required={required} clearable={!required} data={[...kind]} value={form[key] || null} onChange={(v) => set(key, v ?? "")} />;
        const props = { ...rules[key], label, required, value: form[key] ?? "", onChange: (e: { currentTarget: { value: string } }) => set(key, e.currentTarget.value) };
        return kind === "lines" ? <AppTextarea key={key} {...props} /> : <AppTextInput key={key} {...props} />;
      })}
    </SimpleGrid>
  );
}

function useForm(initial: FormValues) {
  const [form, setForm] = useState<FormValues>(initial);
  const set = useCallback((key: string, value: string) => setForm((f) => ({ ...f, [key]: value })), []);
  return [form, set] as const;
}

const STEPS = [
  { label: "Choose application", title: "Which application?", text: "Pick one you already registered. Register a new one only if it is not in the list.", add: "Register a new application" },
  { label: "Choose environment", title: "Where should it run?", text: "Pick an environment. Each one runs on Kubernetes or Docker.", add: "Add another environment" },
  { label: "Deploy", title: "Deploy an image", text: "Give the image that is already built, then deploy it.", add: "" }
] as const;

export function AppDeploymentForms({ controller, token, onCreated, environmentNames }: Readonly<{ controller: DeploymentOrchestratorController; token: string; onCreated: () => void; environmentNames: readonly { value: string; label: string }[] }>) {
  const [apps, setApps] = useState<AppSummary[]>([]);
  const [envs, setEnvs] = useState<AppEnvironmentRow[]>([]);
  const [appId, setAppId] = useState("");
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null);
  const [all, setAll] = useState(false);
  const [step, setStep] = useState(0);
  const [adding, setAdding] = useState(false);
  const [busy, setBusy] = useState(false);
  const [deployed, setDeployed] = useState(false);
  const [app, setApp] = useForm({});
  const [env, setEnv] = useForm({ targetType: "KUBERNETES" });
  const [dep, setDep] = useForm({ strategy: "ROLLING" });

  const selected = envs.find((e) => e.name === dep.environment);
  const onKubernetes = selected?.target.type === "KUBERNETES";
  const sources = useAppSources(token, {
    repositoryId: app.repositoryId ?? "", apps, environmentNames,
    hosts: Boolean(appId) && env.targetType === "DOCKER",
    network: all && onKubernetes, gatewayClusterId: selected?.target.clusterId ?? ""
  });
  const visible = (fields: readonly Field[]) => (all ? fields : fields.filter(([key]) => MAIN_FIELDS.has(key)));
  const moreToggle = <AppCheckbox mt="sm" label="Show optional settings" checked={all} onChange={(e) => setAll(e.currentTarget.checked)} />;
  // With one choice there is nothing to choose.
  useEffect(() => { if (apps.length === 1) setAppId(apps[0]!.id); }, [apps]);
  useEffect(() => { if (envs.length === 1) setDep("environment", envs[0]!.name); }, [envs, setDep]);
  const imageRepository = apps.find((a) => a.id === appId)?.source?.imageRepository ?? "";
  useEffect(() => { setDep("repository", imageRepository); }, [appId, imageRepository, setDep]);
  // The namespace follows the environment name, as on the Deploy tab, until it is typed over.
  const setEnvironmentField = (key: string, value: string) => {
    if (key === "name" && (env.namespace ?? "") === (env.name ?? "")) setEnv("namespace", value);
    setEnv(key, value);
  };
  // Picking a repository fills what it already tells us; whatever the user typed stays.
  const setFromRepository = (key: string, value: string) => {
    setApp(key, value);
    const repository = key === "repositoryId" ? sources.repositories.find((r) => r.repositoryId === value) : undefined;
    if (!repository) return;
    if (!app.name) setApp("name", repository.name.toLowerCase());
    setApp("branch", repository.defaultBranch);
  };

  const loadApps = useCallback(async () => {
    const res = await controller.listApplications(token);
    if (res.success) setApps(res.data);
    else setMessage({ ok: false, text: res.error.message });
    return res.success ? res.data : [];
  }, [controller, token]);
  const loadEnvs = useCallback(async () => {
    if (!appId) return setEnvs([]);
    const res = await controller.listEnvironments(appId, token);
    if (res.success) setEnvs(res.data);
    else setMessage({ ok: false, text: res.error.message });
  }, [appId, controller, token]);
  useEffect(() => { if (token) void loadApps(); }, [loadApps, token]);
  useEffect(() => { if (token) void loadEnvs(); }, [loadEnvs, token]);

  const go = (next: number) => {
    setStep(next);
    setAdding(false);
  };
  const submit = (path: string, body: () => Record<string, unknown>, done: string) => async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    const sent = body();
    setBusy(true);
    const res = await controller.createAppResource(path, sent, token);
    setBusy(false);
    setMessage(res.success ? { ok: true, text: done } : { ok: false, text: res.error.message });
    if (!res.success) return;
    // Re-read only what changed, then move on to what was just created.
    if (path === "/api/v1/apps") {
      const listed = await loadApps();
      const created = listed.find((a) => a.name === sent.name)?.id;
      setAppId(created ?? appId);
      if (created) go(1);
    } else if (path.endsWith("/environments")) {
      await loadEnvs();
      setDep("environment", String(sent.name));
      go(2);
    }
    if (path.endsWith("/deployments")) setDeployed(true);
    onCreated();
  };
  const appPath = `/api/v1/apps/${encodeURIComponent(appId)}`;
  const approval = selected?.requiresApproval;
  // A step opens only when the one before it is complete; earlier steps stay open.
  const reached = !appId ? 0 : envs.length === 0 ? 1 : 2;
  const active = Math.min(step, reached);
  const done = [Boolean(appId), envs.length > 0, deployed];
  const intro = STEPS[active]!;
  // A form shows when there is nothing to pick, or when a new one is asked for.
  const hasChoices = active === 0 ? apps.length > 0 : envs.length > 0;
  const showForm = active === 2 || adding || !hasChoices;
  const chosenApp = apps.find((a) => a.id === appId);
  const list = active === 0
    ? <PickList title="Your applications" empty="None yet. Register your first one below." selected={appId} onPick={setAppId}
        rows={apps.map((a) => ({ id: a.id, name: a.name, detail: a.source?.imageRepository ?? "" }))} />
    : active === 1
      ? <PickList title="Environments" empty="None yet. Add one below." selected={dep.environment ?? ""} onPick={(v) => setDep("environment", v)}
          rows={envs.map((e) => ({ id: e.name, name: e.name, detail: word(e.target.type) }))} />
      : <PickList title="You are deploying" empty="" selected=""
          rows={[{ id: "app", name: chosenApp?.name ?? "", detail: "Application" }, ...(selected ? [{ id: "env", name: selected.name, detail: word(selected.target.type) }] : [])]} />;

  return (
    <Stack gap={UI_SPACE.lg}>
      {message && <NoticeAlert notice={message} onClose={() => setMessage(null)} />}
      <StepHeader labels={STEPS.map((v) => v.label)} active={active} reached={reached} done={done} onSelect={go} />
      <SimpleGrid cols={{ base: 1, md: 2 }} spacing={UI_SPACE.lg}>
        <Stack gap={UI_SPACE.sm} align="flex-start">
          <Title order={4}>{intro.title}</Title>
          <Text size="sm" c="dimmed">{intro.text}</Text>
          {active < 2 && hasChoices && (
            <AppButton compact intent="subtle" aria-expanded={adding} onClick={() => setAdding(!adding)}>{adding ? "Close the form" : intro.add}</AppButton>
          )}
        </Stack>
        {list}
      </SimpleGrid>
      {active === 0 && showForm && (
      <Fieldset legend="New application">
        <form onSubmit={(e) => void submit("/api/v1/apps", () => applicationBody(app), "Application registered. Next: add an environment.")(e)}>
          <Inputs fields={visible(APP_FIELDS)} form={app} set={setFromRepository} choices={sources.application} />
          {moreToggle}
          <Group justify="flex-end" mt="sm" wrap="wrap"><AppButton type="submit" loading={busy}>Register application</AppButton></Group>
        </form>
      </Fieldset>
      )}
      {active === 1 && showForm && (
        <Fieldset legend="New environment">
          <form onSubmit={(e) => void submit(`${appPath}/environments`, () => environmentBody(env), "Environment added. Next: deploy.")(e)}>
            <Inputs rules={{}} fields={[...ENV_FIELDS, ...(TARGET_FIELDS[env.targetType ?? ""] ?? [])]} form={env} set={setEnvironmentField} choices={sources.environment} />
            <AppCheckbox mt="sm" label="Deployments here require approval" checked={env.requiresApproval === "true"} onChange={(e) => setEnv("requiresApproval", String(e.currentTarget.checked))} />
            <Group justify="flex-end" mt="sm" wrap="wrap"><AppButton type="submit" loading={busy}>Add environment</AppButton></Group>
          </form>
        </Fieldset>
      )}
      {active === 2 && (
        <Fieldset legend="Deploy an image">
          <form onSubmit={(e) => void submit(`${appPath}/deployments`, () => deploymentBody(onKubernetes ? dep : { ...dep, meshEnabled: "", domainId: "", path: "", gatewayId: "" }), "Deployment requested.")(e)}>
            <AppSelect mb="sm" label="Environment" required data={envs.map((e) => e.name)} value={dep.environment || null} onChange={(v) => setDep("environment", v ?? "")} />
            {approval && (
              <Alert color={THEME_STATUS_COLOR.danger} icon={<IconAlertTriangle size={16} aria-hidden="true" />} role="alert" mb="sm">
                This environment requires approval. The platform cannot verify approvals yet, so the deployment will be refused.
              </Alert>
            )}
            <Inputs fields={visible(DEPLOY_FIELDS)} form={dep} set={setDep} />
            {moreToggle}
            {onKubernetes && (
              <Fieldset legend="Network" mt="sm">
                <AppCheckbox mb="sm" label="Join the service mesh" description="A platform admin turns on sidecar injection per namespace in the mesh page" checked={dep.meshEnabled === "true"} onChange={(e) => setDep("meshEnabled", String(e.currentTarget.checked))} />
                {all && <Inputs fields={NETWORK_FIELDS} form={dep} set={setDep} choices={sources.network} />}
              </Fieldset>
            )}
            <Group justify="flex-end" mt="sm" wrap="wrap"><AppButton type="submit" loading={busy}>Deploy</AppButton></Group>
          </form>
        </Fieldset>
      )}
      <Group gap="sm">
        <AppButton intent="secondary" disabled={active === 0} leftSection={<IconChevronLeft size={14} aria-hidden="true" />} onClick={() => go(active - 1)}>Previous</AppButton>
        {active < 2 && <AppButton disabled={active >= reached} rightSection={<IconChevronRight size={14} aria-hidden="true" />} onClick={() => go(active + 1)}>Next step</AppButton>}
      </Group>
    </Stack>
  );
}
