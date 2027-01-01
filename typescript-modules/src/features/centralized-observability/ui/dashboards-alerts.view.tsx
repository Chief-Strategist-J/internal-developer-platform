/**
 * Blueprint: Grafana Dashboards and Alert Rules management with :validate, ETag/If-Match patching, duplicate, and two-step delete-plan flows.
 * Invariants: destructive deletes require planning first (POST .../delete-plan) and user confirmation before DELETE ?planId=.
 */
"use client";

import { useState } from "react";
import { Badge, Card, Code, Group, ScrollArea, Stack, Tabs, Title } from "@mantine/core";
import type { ProblemDetails } from "../../../shared/errors/problem";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppJsonInput, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert, ProblemAlert } from "../../../shared/ui/problem-alert";
import {
  createAlertRule,
  createDashboard,
  deleteAlertRule,
  deleteDashboard,
  duplicateDashboard,
  getAlertRule,
  getDashboard,
  listAlertRules,
  patchAlertRule,
  patchDashboard,
  planAlertRuleDelete,
  planDashboardDelete,
  validateAlertRule,
  validateDashboard
} from "../adapter/dashboards-alerts.adapter";
import { problemOf } from "../adapter/http";
import {
  parseJsonObject,
  validateAlertRuleRequest,
  validateDashboardRequest,
  type DeletePlanResource
} from "../models/dashboards-alerts.model";

type Props = Readonly<{ token: string; baseUrl: string }>;

function JsonBox({ data }: Readonly<{ data: unknown }>) {
  return (
    <ScrollArea.Autosize mah={360}>
      <Code block>{JSON.stringify(data, null, 2)}</Code>
    </ScrollArea.Autosize>
  );
}

function DashboardsPanel({ baseUrl, token }: Props) {
  const [dashboardId, setDashboardId] = useState("");
  const [folderUid, setFolderUid] = useState("");
  const [message, setMessage] = useState("");
  const [duplicateTitle, setDuplicateTitle] = useState("");
  const [ifMatch, setIfMatch] = useState("");
  const [payloadText, setPayloadText] = useState('{\n  "title": ""\n}');
  const [plan, setPlan] = useState<DeletePlanResource>();
  const [result, setResult] = useState<{ label: string; data: unknown }>();
  const [notice, setNotice] = useState("");
  const [error, setError] = useState<ProblemDetails>();
  const [busy, setBusy] = useState(false);

  const readRequest = () => {
    const parsed = parseJsonObject(payloadText);
    if (!parsed.ok) {
      setError({ title: "Invalid JSON", detail: parsed.error });
      return null;
    }
    const req = { dashboard: parsed.value, folderUid: folderUid.trim(), message: message.trim() };
    const invalid = validateDashboardRequest(req);
    if (invalid) {
      setError({ title: "Invalid dashboard", detail: invalid });
      return null;
    }
    return req;
  };

  const run = async (label: string, fn: () => Promise<unknown>, okText?: string) => {
    setBusy(true);
    setError(undefined);
    setNotice("");
    try {
      setResult({ label, data: await fn() });
      if (okText) setNotice(okText);
    } catch (e) {
      setError(problemOf(e));
    }
    setBusy(false);
  };

  return (
    <Stack gap={UI_SPACE.lg}>
      <Card withBorder>
        <Stack gap={UI_SPACE.sm}>
          <Title order={5}>Load / manage dashboard</Title>
          <Group grow wrap="wrap">
            <AppTextInput label="Dashboard UID" value={dashboardId} onChange={(e) => { setDashboardId(e.currentTarget.value); setPlan(undefined); }} />
            <AppTextInput label="If-Match (ETag / quoted version)" value={ifMatch} onChange={(e) => setIfMatch(e.currentTarget.value)} />
            <AppTextInput label="Duplicate title" value={duplicateTitle} onChange={(e) => setDuplicateTitle(e.currentTarget.value)} />
          </Group>
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <AppButton
              compact
              intent="secondary"
              loading={busy}
              disabled={!dashboardId.trim()}
              onClick={() => void run("Loaded dashboard", async () => {
                const res = await getDashboard(baseUrl, token, dashboardId.trim());
                if (res.etag) setIfMatch(res.etag);
                return res;
              })}
            >
              Load
            </AppButton>
            <AppButton
              compact
              intent="secondary"
              loading={busy}
              disabled={!dashboardId.trim() || !duplicateTitle.trim()}
              onClick={() => void run("Duplicated dashboard", () => duplicateDashboard(baseUrl, token, dashboardId.trim(), { title: duplicateTitle.trim() }), "Dashboard duplicated.")}
            >
              Duplicate
            </AppButton>
            <AppButton
              compact
              intent="secondary"
              loading={busy}
              disabled={!dashboardId.trim()}
              onClick={() => void run("Delete plan", async () => {
                const created = await planDashboardDelete(baseUrl, token, dashboardId.trim());
                setPlan(created);
                return created;
              }, "Delete plan created. Confirm deletion to apply.")}
            >
              Plan delete
            </AppButton>
            {plan && (
              <AppButton
                compact
                intent="danger"
                disabled={busy}
                confirmTitle="Delete dashboard"
                confirmLabel="Delete"
                confirmMessage={`Apply delete plan ${plan.id} to remove dashboard "${dashboardId}"?`}
                onClick={() => void run("Deleted dashboard", async () => {
                  await deleteDashboard(baseUrl, token, dashboardId.trim(), plan.id);
                  setPlan(undefined);
                  return { deleted: true, planId: plan.id };
                }, "Dashboard deleted.")}
              >
                Apply delete ({plan.id})
              </AppButton>
            )}
          </Group>
        </Stack>
      </Card>
      <Card withBorder>
        <Stack gap={UI_SPACE.sm}>
          <Title order={5}>Create / validate / patch dashboard</Title>
          <Group grow wrap="wrap">
            <AppTextInput label="Folder UID" value={folderUid} onChange={(e) => setFolderUid(e.currentTarget.value)} />
            <AppTextInput label="Message" value={message} onChange={(e) => setMessage(e.currentTarget.value)} />
          </Group>
          <AppJsonInput label="Dashboard JSON object" minRows={6} value={payloadText} onChange={setPayloadText} />
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <AppButton compact intent="secondary" loading={busy} onClick={() => {
              const req = readRequest();
              if (req) void run("Validation result", () => validateDashboard(baseUrl, token, req));
            }}>Validate</AppButton>
            <AppButton compact loading={busy} onClick={() => {
              const req = readRequest();
              if (req) void run("Created dashboard", () => createDashboard(baseUrl, token, req), "Dashboard created.");
            }}>Create</AppButton>
            <AppButton compact loading={busy} disabled={!dashboardId.trim() || !ifMatch.trim()} onClick={() => {
              const req = readRequest();
              if (req) void run("Patched dashboard", () => patchDashboard(baseUrl, token, dashboardId.trim(), ifMatch.trim(), req), "Dashboard updated.");
            }}>Patch</AppButton>
          </Group>
        </Stack>
      </Card>
      {notice && <NoticeAlert notice={{ ok: true, text: notice }} onClose={() => setNotice("")} />}
      {error && <ProblemAlert problem={error} />}
      {result && <Card withBorder><Stack gap={UI_SPACE.sm}><Title order={5}>{result.label}</Title><JsonBox data={result.data} /></Stack></Card>}
    </Stack>
  );
}

function AlertRulesPanel({ baseUrl, token }: Props) {
  const [ruleId, setRuleId] = useState("");
  const [ifMatch, setIfMatch] = useState("");
  const [payloadText, setPayloadText] = useState('{\n  "title": ""\n}');
  const [rules, setRules] = useState<Record<string, unknown>[]>();
  const [plan, setPlan] = useState<DeletePlanResource>();
  const [result, setResult] = useState<{ label: string; data: unknown }>();
  const [notice, setNotice] = useState("");
  const [error, setError] = useState<ProblemDetails>();
  const [busy, setBusy] = useState(false);

  const readRequest = () => {
    const parsed = parseJsonObject(payloadText);
    if (!parsed.ok) {
      setError({ title: "Invalid JSON", detail: parsed.error });
      return null;
    }
    const req = { rule: parsed.value };
    const invalid = validateAlertRuleRequest(req);
    if (invalid) {
      setError({ title: "Invalid alert rule", detail: invalid });
      return null;
    }
    return req;
  };

  const run = async (label: string, fn: () => Promise<unknown>, okText?: string) => {
    setBusy(true);
    setError(undefined);
    setNotice("");
    try {
      setResult({ label, data: await fn() });
      if (okText) setNotice(okText);
    } catch (e) {
      setError(problemOf(e));
    }
    setBusy(false);
  };

  return (
    <Stack gap={UI_SPACE.lg}>
      <Card withBorder>
        <Stack gap={UI_SPACE.sm}>
          <Group justify="space-between">
            <Title order={5}>Alert rules</Title>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Alert rules", async () => {
              const list = await listAlertRules(baseUrl, token);
              setRules(list);
              return list;
            })}>List rules</AppButton>
          </Group>
          {rules && <Badge variant="light">{rules.length} rules loaded</Badge>}
          <Group grow wrap="wrap">
            <AppTextInput label="Rule UID" value={ruleId} onChange={(e) => { setRuleId(e.currentTarget.value); setPlan(undefined); }} />
            <AppTextInput label="If-Match (ETag)" value={ifMatch} onChange={(e) => setIfMatch(e.currentTarget.value)} />
          </Group>
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <AppButton
              compact
              intent="secondary"
              loading={busy}
              disabled={!ruleId.trim()}
              onClick={() => void run("Loaded alert rule", async () => {
                const res = await getAlertRule(baseUrl, token, ruleId.trim());
                if (res.etag) setIfMatch(res.etag);
                return res;
              })}
            >
              Load
            </AppButton>
            <AppButton
              compact
              intent="secondary"
              loading={busy}
              disabled={!ruleId.trim()}
              onClick={() => void run("Delete plan", async () => {
                const created = await planAlertRuleDelete(baseUrl, token, ruleId.trim());
                setPlan(created);
                return created;
              }, "Delete plan created. Confirm deletion to apply.")}
            >
              Plan delete
            </AppButton>
            {plan && (
              <AppButton
                compact
                intent="danger"
                disabled={busy}
                confirmTitle="Delete alert rule"
                confirmLabel="Delete"
                confirmMessage={`Apply delete plan ${plan.id} to remove alert rule "${ruleId}"?`}
                onClick={() => void run("Deleted alert rule", async () => {
                  await deleteAlertRule(baseUrl, token, ruleId.trim(), plan.id);
                  setPlan(undefined);
                  return { deleted: true, planId: plan.id };
                }, "Alert rule deleted.")}
              >
                Apply delete ({plan.id})
              </AppButton>
            )}
          </Group>
        </Stack>
      </Card>
      <Card withBorder>
        <Stack gap={UI_SPACE.sm}>
          <Title order={5}>Create / validate / patch alert rule</Title>
          <AppJsonInput label="Rule JSON object" minRows={6} value={payloadText} onChange={setPayloadText} />
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <AppButton compact intent="secondary" loading={busy} onClick={() => {
              const req = readRequest();
              if (req) void run("Validation result", () => validateAlertRule(baseUrl, token, req));
            }}>Validate</AppButton>
            <AppButton compact loading={busy} onClick={() => {
              const req = readRequest();
              if (req) void run("Created alert rule", () => createAlertRule(baseUrl, token, req), "Alert rule created.");
            }}>Create</AppButton>
            <AppButton compact loading={busy} disabled={!ruleId.trim() || !ifMatch.trim()} onClick={() => {
              const req = readRequest();
              if (req) void run("Patched alert rule", () => patchAlertRule(baseUrl, token, ruleId.trim(), ifMatch.trim(), req), "Alert rule updated.");
            }}>Patch</AppButton>
          </Group>
        </Stack>
      </Card>
      {notice && <NoticeAlert notice={{ ok: true, text: notice }} onClose={() => setNotice("")} />}
      {error && <ProblemAlert problem={error} />}
      {result && <Card withBorder><Stack gap={UI_SPACE.sm}><Title order={5}>{result.label}</Title><JsonBox data={result.data} /></Stack></Card>}
    </Stack>
  );
}

export function DashboardsAlertsView({ token, baseUrl }: Props) {
  return (
    <Tabs defaultValue="dashboards" keepMounted={false}>
      <Tabs.List className="portal-tabs-list" mb="md">
        <Tabs.Tab value="dashboards">Dashboards</Tabs.Tab>
        <Tabs.Tab value="alert-rules">Alert rules</Tabs.Tab>
      </Tabs.List>
      <Tabs.Panel value="dashboards"><DashboardsPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
      <Tabs.Panel value="alert-rules"><AlertRulesPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
    </Tabs>
  );
}
