"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Alert, Fieldset, Group, SimpleGrid, Stack } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppCheckbox, AppSelect, AppTextInput, AppTextarea } from "../../../shared/ui/inputs";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { applicationBody, deploymentBody, environmentBody, type AppEnvironmentRow, type AppSummary, type FormValues } from "../models/deployment-orchestrator.app-deployment.model";

type Kind = "text" | "lines" | readonly string[];
type Field = readonly [key: string, label: string, kind?: Kind, required?: boolean];

const APP_FIELDS: Field[] = [["name", "Application name", "text", true], ["displayName", "Display name"], ["description", "Description"], ["ownerTeam", "Owner team"], ["repositoryId", "Repository ID"], ["branch", "Branch"], ["dockerfilePath", "Dockerfile path"], ["contextDir", "Build context folder"], ["imageRepository", "Image repository"], ["registryId", "Registry ID"]];
const ENV_FIELDS: Field[] = [["name", "Environment name", "text", true], ["targetType", "Runs on", ["KUBERNETES", "DOCKER"], true]];
const TARGET_FIELDS: Record<string, Field[]> = { KUBERNETES: [["clusterId", "Cluster ID", "text", true], ["namespace", "Namespace", "text", true]], DOCKER: [["hostId", "Docker host ID", "text", true]] };
const NETWORK_FIELDS: Field[] = [["domainId", "Domain ID (dom_..., verified)"], ["path", "URL path (starts with /, needs a domain)"], ["gatewayId", "Gateway ID (mgw_..., needs a domain)"]];
const DEPLOY_FIELDS: Field[] = [
  ["repository", "Image repository", "text", true], ["digest", "Image digest (sha256:...)"], ["tag", "Image tag"], ["replicas", "Replicas", "text", true],
  ["strategy", "Strategy", ["ROLLING", "RECREATE"], true], ["ports", "Ports, one per line (web:8080/TCP)", "lines"], ["cpu", "CPU (500m or 2)"], ["memory", "Memory (512Mi)"],
  ["healthType", "Health check", ["HTTP", "TCP", "EXEC"]], ["healthPath", "Health check path"], ["healthPort", "Health check port"], ["healthCommand", "Health check command, one argument per line", "lines"],
  ["intervalSeconds", "Check every (seconds)"], ["timeoutSeconds", "Check timeout (seconds)"], ["retries", "Failures allowed"], ["startPeriodSeconds", "Start delay (seconds)"],
  ["command", "Start command, one argument per line", "lines"], ["args", "Arguments, one per line", "lines"], ["buildId", "Build ID"], ["reason", "Reason"], ["approvalId", "Approval ID"]
];

function Inputs({ fields, form, set }: Readonly<{ fields: readonly Field[]; form: FormValues; set: (key: string, value: string) => void }>) {
  return (
    <SimpleGrid cols={{ base: 1, sm: 2 }}>
      {fields.map(([key, label, kind = "text", required]) => {
        if (typeof kind !== "string") return <AppSelect key={key} label={label} required={required} clearable={!required} data={[...kind]} value={form[key] || null} onChange={(v) => set(key, v ?? "")} />;
        const props = { label, required, value: form[key] ?? "", onChange: (e: { currentTarget: { value: string } }) => set(key, e.currentTarget.value) };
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

export function AppDeploymentForms({ controller, token, onCreated }: Readonly<{ controller: DeploymentOrchestratorController; token: string; onCreated: () => void }>) {
  const [apps, setApps] = useState<AppSummary[]>([]);
  const [envs, setEnvs] = useState<AppEnvironmentRow[]>([]);
  const [appId, setAppId] = useState("");
  const [message, setMessage] = useState("");
  const [app, setApp] = useForm({});
  const [env, setEnv] = useForm({ targetType: "KUBERNETES" });
  const [dep, setDep] = useForm({ strategy: "ROLLING" });

  const loadApps = useCallback(async () => {
    const res = await controller.listApplications(token);
    if (res.success) setApps(res.data);
    else setMessage(res.error.message);
  }, [controller, token]);
  const loadEnvs = useCallback(async () => {
    if (!appId) return setEnvs([]);
    const res = await controller.listEnvironments(appId, token);
    if (res.success) setEnvs(res.data);
    else setMessage(res.error.message);
  }, [appId, controller, token]);
  useEffect(() => { if (token) void loadApps(); }, [loadApps, token]);
  useEffect(() => { if (token) void loadEnvs(); }, [loadEnvs, token]);

  const submit = (path: string, body: () => Record<string, unknown>, done: string) => async (event: FormEvent) => {
    event.preventDefault();
    const res = await controller.createAppResource(path, body(), token);
    setMessage(res.success ? done : res.error.message);
    if (!res.success) return;
    await Promise.all([loadApps(), loadEnvs()]);
    onCreated();
  };
  const appPath = `/api/v1/apps/${encodeURIComponent(appId)}`;
  const selected = envs.find((e) => e.name === dep.environment);
  const approval = selected?.requiresApproval;
  const onKubernetes = selected?.target.type === "KUBERNETES";

  return (
    <Stack>
      {message && <Alert role="status">{message}</Alert>}
      <Fieldset legend="1. Register an application">
        <form onSubmit={(e) => void submit("/api/v1/apps", () => applicationBody(app), "Application registered.")(e)}>
          <Inputs fields={APP_FIELDS} form={app} set={setApp} />
          <Group justify="flex-end" mt="sm"><AppButton type="submit">Register application</AppButton></Group>
        </form>
      </Fieldset>
      <AppSelect label="Application" data={apps.map((a) => ({ value: a.id, label: a.name }))} value={appId || null} onChange={(v) => setAppId(v ?? "")} />
      {appId && (
        <Fieldset legend="2. Add an environment">
          <form onSubmit={(e) => void submit(`${appPath}/environments`, () => environmentBody(env), "Environment added.")(e)}>
            <Inputs fields={[...ENV_FIELDS, ...(TARGET_FIELDS[env.targetType ?? ""] ?? [])]} form={env} set={setEnv} />
            <AppCheckbox mt="sm" label="Deployments here require approval" checked={env.requiresApproval === "true"} onChange={(e) => setEnv("requiresApproval", String(e.currentTarget.checked))} />
            <Group justify="flex-end" mt="sm"><AppButton type="submit">Add environment</AppButton></Group>
          </form>
        </Fieldset>
      )}
      {appId && envs.length > 0 && (
        <Fieldset legend="3. Deploy">
          <form onSubmit={(e) => void submit(`${appPath}/deployments`, () => deploymentBody(onKubernetes ? dep : { ...dep, meshEnabled: "", domainId: "", path: "", gatewayId: "" }), "Deployment requested.")(e)}>
            <AppSelect mb="sm" label="Environment" required data={envs.map((e) => e.name)} value={dep.environment || null} onChange={(v) => setDep("environment", v ?? "")} />
            {approval && <Alert role="alert" mb="sm">This environment requires approval. The platform cannot verify approvals yet, so the deployment will be refused.</Alert>}
            <Inputs fields={DEPLOY_FIELDS} form={dep} set={setDep} />
            {onKubernetes && (
              <Fieldset legend="Network" mt="sm">
                <AppCheckbox mb="sm" label="Join the service mesh" description="A platform admin turns on sidecar injection per namespace in the mesh page" checked={dep.meshEnabled === "true"} onChange={(e) => setDep("meshEnabled", String(e.currentTarget.checked))} />
                <Inputs fields={NETWORK_FIELDS} form={dep} set={setDep} />
              </Fieldset>
            )}
            <Group justify="flex-end" mt="sm"><AppButton type="submit">Deploy</AppButton></Group>
          </form>
        </Fieldset>
      )}
    </Stack>
  );
}
