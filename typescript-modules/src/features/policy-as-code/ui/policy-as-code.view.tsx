"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { FIELD_RULES } from "../../../shared/field-rules";
import { Alert, Badge, Code, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { IconAlertTriangle, IconPlus, IconShieldCheck } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppAutocomplete, AppSelect, AppSwitch, AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import {
  AdmissionVerdict,
  AuditScanReport,
  EnforcementPoint,
  PolicyAsCodeHttpAdapter,
  PolicyLifecycleEvent,
  PolicyLifecycleState,
  PolicyRecord,
  PolicySeverity,
  PolicySource,
  PolicyViolationRecord
} from "../adapter/policy-as-code.adapter";
import { allPages } from "../../../shared/utils.pages";

const LIFECYCLE_COLOR: Record<PolicyLifecycleState, string> = {
  DRAFT: THEME_STATUS_COLOR.neutral,
  CI_ONLY: THEME_STATUS_COLOR.active,
  AUDIT: THEME_STATUS_COLOR.warn,
  WARN: THEME_STATUS_COLOR.pending,
  DENY: THEME_STATUS_COLOR.ok,
  ROLLED_BACK: THEME_STATUS_COLOR.warn,
  RETIRED: THEME_STATUS_COLOR.danger
};

function severityColor(severity: PolicySeverity): string {
  if (severity === "CRITICAL") return THEME_STATUS_COLOR.danger;
  if (severity === "HIGH") return THEME_STATUS_COLOR.warn;
  if (severity === "MEDIUM") return THEME_STATUS_COLOR.pending;
  return THEME_STATUS_COLOR.neutral;
}

function isJson(text: string): boolean {
  try {
    JSON.parse(text);
    return true;
  } catch {
    return false;
  }
}

export function AuditScanReportPanel({ report }: Readonly<{ report: AuditScanReport }>) {
  const hasFindings = (report.findings ?? []).length > 0;
  return (
    <Paper
      withBorder
      p={16}
      radius="lg"
      bg="var(--bg-surface)"
      style={{
        borderLeft: `3px solid var(--mantine-color-${hasFindings ? THEME_STATUS_COLOR.warn : THEME_STATUS_COLOR.ok}-6)`
      }}
    >
      <Stack gap={12}>
        <Group justify="space-between" wrap="wrap" gap={8}>
          <Text size="sm" fw={600} c="var(--text-primary)" style={{ letterSpacing: "-0.015em" }}>
            Audit scan report
          </Text>
          <Badge size="xs" radius="sm" variant="dot" color={hasFindings ? THEME_STATUS_COLOR.warn : THEME_STATUS_COLOR.ok}>
            {hasFindings ? `${(report.findings ?? []).length} finding${(report.findings ?? []).length === 1 ? "" : "s"}` : "Clean"}
          </Badge>
        </Group>
        <SimpleGrid cols={{ base: 2, sm: 4 }} spacing={8} verticalSpacing={8}>
          <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
            <Stack gap={4}>
              <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Workloads scanned</Text>
              <Text fz={20} lh={1.2} fw={600} c="var(--text-primary)" className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{report.totalWorkloadsScanned}</Text>
            </Stack>
          </Paper>
          <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
            <Stack gap={4}>
              <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Policies evaluated</Text>
              <Text fz={20} lh={1.2} fw={600} c="var(--text-primary)" className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{report.totalPoliciesEvaluated}</Text>
            </Stack>
          </Paper>
          <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
            <Stack gap={4}>
              <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Duration</Text>
              <Text fz={20} lh={1.2} fw={600} c="var(--text-primary)" className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{report.durationMs}ms</Text>
            </Stack>
          </Paper>
          <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
            <Stack gap={4}>
              <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Findings</Text>
              <Text fz={20} lh={1.2} fw={600} c={hasFindings ? THEME_STATUS_COLOR.warn : THEME_STATUS_COLOR.ok} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{(report.findings ?? []).length}</Text>
            </Stack>
          </Paper>
        </SimpleGrid>
        {!hasFindings ? (
          <Text size="sm" c="dimmed">
            No policy violations found across scanned workloads.
          </Text>
        ) : (
          <Table.ScrollContainer minWidth={680}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Severity</Table.Th>
                  <Table.Th>Policy ID</Table.Th>
                  <Table.Th>Workload</Table.Th>
                  <Table.Th>Namespace</Table.Th>
                  <Table.Th>Enforcement point</Table.Th>
                  <Table.Th>Message</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {(report.findings ?? []).map((finding, index) => (
                  <Table.Tr key={`${finding.policyId}-${finding.workloadId}-${finding.namespace}-${index}`}>
                    <Table.Td>
                      <Badge size="xs" radius="sm" variant="light" color={severityColor(finding.severity)}>
                        {finding.severity}
                      </Badge>
                    </Table.Td>
                    <Table.Td>
                      <Code className="tabular-nums">{finding.policyId}</Code>
                    </Table.Td>
                    <Table.Td>
                      <Code>{finding.workloadId || "—"}</Code>
                    </Table.Td>
                    <Table.Td>{finding.namespace || "—"}</Table.Td>
                    <Table.Td>
                      <Code>{finding.enforcement}</Code>
                    </Table.Td>
                    <Table.Td>{finding.message}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
      </Stack>
    </Paper>
  );
}

const NEXT_EVENT: Partial<Record<PolicyLifecycleState, { event: PolicyLifecycleEvent; label: string }>> = {
  DRAFT: { event: "PROMOTE_TO_CI_ONLY", label: "Promote to CI" },
  CI_ONLY: { event: "PROMOTE_TO_AUDIT", label: "Promote to Audit" },
  AUDIT: { event: "PROMOTE_TO_WARN", label: "Promote to Warn" },
  WARN: { event: "PROMOTE_TO_DENY", label: "Promote to Deny" },
  ROLLED_BACK: { event: "REOPEN_DRAFT", label: "Reopen Draft" }
};

export function PolicyAsCodeViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new PolicyAsCodeHttpAdapter(baseUrl), [baseUrl]);
  const [policies, setPolicies] = useState<readonly PolicyRecord[]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [externalId, setExternalId] = useState("");
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [source, setSource] = useState<PolicySource>("API");
  const [enforcementPoint, setEnforcementPoint] = useState<EnforcementPoint>("CEL");
  const [severity, setSeverity] = useState<PolicySeverity>("HIGH");
  const [lifecycleState, setLifecycleState] = useState<PolicyLifecycleState>("DRAFT");
  const [ruleExpression, setRuleExpression] = useState("privileged == false");
  const [detectionPair, setDetectionPair] = useState("");
  const [exceptable, setExceptable] = useState(true);

  const [namespace, setNamespace] = useState("");
  const [workloadId, setWorkloadId] = useState("");
  const [callerRole, setCallerRole] = useState("Developer");
  const [resourceJson, setResourceJson] = useState('{"privileged":true}');
  const manifestError = resourceJson.trim() && !isJson(resourceJson) ? "Enter valid JSON." : undefined;
  const [verdict, setVerdict] = useState<AdmissionVerdict | null>(null);
  const [scanReport, setScanReport] = useState<AuditScanReport | null>(null);

  const [selectedPolicy, setSelectedPolicy] = useState<PolicyRecord | null>(null);
  const [violations, setViolations] = useState<readonly PolicyViolationRecord[]>([]);
  const [excWorkload, setExcWorkload] = useState("");
  const [excNamespace, setExcNamespace] = useState("");
  const [excApprover, setExcApprover] = useState("");
  const [excJustification, setExcJustification] = useState("");

  const load = useCallback(async (cursor = "") => {
    if (!token) {
      setPolicies([]);
      setNextCursor("");
      return;
    }
    const res = await api.listPolicies(token, "", cursor);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setPolicies((current) => (cursor ? [...current, ...res.data.items] : res.data.items));
    setNextCursor(res.data.nextCursor);
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const runAction = async (fn: () => Promise<{ success: boolean; error?: Error }>, successText: string) => {
    setBusy(true);
    const res = await fn();
    setBusy(false);
    setNotice(res.success ? { ok: true, text: successText } : { ok: false, text: res.error?.message ?? "Request failed" });
    if (res.success) await load();
    return res.success;
  };

  const loadViolations = async (policy: PolicyRecord) => {
    setSelectedPolicy(policy);
    const res = await allPages((c) => api.listViolations(token, policy.ID, "", c));
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      setViolations([]);
      return;
    }
    setViolations(res.data.items);
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    const okCreated = await runAction(
      () => api.createPolicy(token, {
        ExternalID: externalId,
        Name: name,
        Description: description,
        Source: source,
        EnforcementPoint: enforcementPoint,
        Severity: severity,
        LifecycleState: lifecycleState,
        RuleExpression: ruleExpression,
        Exceptable: exceptable,
        DetectionPair: detectionPair
      }),
      "Policy created."
    );
    if (okCreated) {
      setExternalId("");
      setName("");
      setDescription("");
    }
  };

  const handleEvaluate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (manifestError) return;
    setBusy(true);
    const res = await api.evaluateAdmission(token, {
      Namespace: namespace,
      WorkloadID: workloadId,
      CallerRole: callerRole,
      ResourceJSON: resourceJson
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setVerdict(res.data);
  };

  const handleAuditScan = async () => {
    if (!namespace || !workloadId) {
      setNotice({ ok: false, text: "Choose a namespace and workload under Admission evaluation first." });
      return;
    }
    setBusy(true);
    const res = await api.executeAuditScan(token, {
      workloads: [{ namespace, workloadId, resourceJson }],
      policies
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setScanReport(res.data);
    setNotice({ ok: true, text: `Audit scan evaluated ${res.data.totalPoliciesEvaluated} policies.` });
  };

  const handleRequestException = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedPolicy) return;
    const expiresAt = new Date(Date.now() + 7 * 24 * 3600 * 1000).toISOString();
    const okSaved = await runAction(
      () => api.requestException(token, selectedPolicy.ID, {
        WorkloadID: excWorkload,
        Namespace: excNamespace,
        ApproverID: excApprover,
        Justification: excJustification,
        Status: "ACTIVE",
        ExpiresAt: expiresAt
      }),
      `Exception requested for ${selectedPolicy.Name}.`
    );
    if (okSaved) {
      setExcWorkload("");
      setExcNamespace("");
      setExcJustification("");
    }
  };

  if (!token) return <SignInRequired title="Sign in to manage policies" onSignIn={onSignIn} />;

  const denyCount = policies.filter((p) => p.LifecycleState === "DENY").length;
  const auditWarnCount = policies.filter((p) => p.LifecycleState === "AUDIT" || p.LifecycleState === "WARN").length;
  const highSeverityCount = policies.filter((p) => p.Severity === "CRITICAL" || p.Severity === "HIGH").length;

  return (
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}

      <SimpleGrid cols={{ base: 2, lg: 4 }} spacing={8} verticalSpacing={8}>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Loaded policies</Text>
            <Text fz={22} lh={1.15} fw={600} c="var(--text-primary)" className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{policies.length}</Text>
            <Text fz={11} c="var(--text-secondary)">Registered controls</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Enforcing (Deny)</Text>
            <Text fz={22} lh={1.15} fw={600} c={denyCount > 0 ? THEME_STATUS_COLOR.ok : "var(--text-primary)"} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{denyCount}</Text>
            <Text fz={11} c="var(--text-secondary)">Blocking admission</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Audit / Warn</Text>
            <Text fz={22} lh={1.15} fw={600} c={auditWarnCount > 0 ? THEME_STATUS_COLOR.warn : "var(--text-primary)"} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{auditWarnCount}</Text>
            <Text fz={11} c="var(--text-secondary)">Non-blocking rollout</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Critical / High</Text>
            <Text fz={22} lh={1.15} fw={600} c={highSeverityCount > 0 ? THEME_STATUS_COLOR.danger : "var(--text-primary)"} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{highSeverityCount}</Text>
            <Text fz={11} c="var(--text-secondary)">Elevated severity</Text>
          </Stack>
        </Paper>
      </SimpleGrid>

      <Paper withBorder w="100%" p={16} radius="lg" bg="var(--bg-surface)">
        <Stack gap={12}>
          <SectionHeader title="New policy" icon={<IconPlus size={15} aria-hidden="true" />} />
          <form onSubmit={(e) => void handleCreate(e)}>
            <Stack gap={10}>
              <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={8} verticalSpacing={8}>
                <AppTextInput clearable label="External ID" description="Unique rule reference identifier across policy catalogs" required {...FIELD_RULES.policyExternalId} value={externalId} onChange={(e) => setExternalId(e.currentTarget.value)} />
                <AppTextInput clearable label="Name" description="Human-readable policy title shown in admission reports" required {...FIELD_RULES.policyName} value={name} onChange={(e) => setName(e.currentTarget.value)} />
                <AppAutocomplete label="Detection pair" description="Linked runtime detection rule paired with this policy" required data={[...new Set(policies.map((p) => p.DetectionPair).filter(Boolean))]} value={detectionPair} onChange={setDetectionPair} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 2, md: 4 }} spacing={8} verticalSpacing={8}>
                <AppSelect searchable label="Source" description="Origin managing this policy definition" data={["API", "GIT", "SYSTEM"]} value={source} onChange={(v) => setSource((v as PolicySource) ?? "API")} />
                <AppSelect searchable label="Enforcement" description="Admission or pipeline point evaluating this rule" data={["CEL", "PSA", "PC", "BA", "ORG", "CI", "ACD"]} value={enforcementPoint} onChange={(v) => setEnforcementPoint((v as EnforcementPoint) ?? "CEL")} />
                <AppSelect searchable label="Severity" description="Impact classification assigned to policy violations" data={["CRITICAL", "HIGH", "MEDIUM", "ADVISORY"]} value={severity} onChange={(v) => setSeverity((v as PolicySeverity) ?? "HIGH")} />
                <AppSelect searchable label="Initial state" description="Starting enforcement lifecycle stage" data={["DRAFT", "CI_ONLY", "AUDIT", "WARN", "DENY"]} value={lifecycleState} onChange={(v) => setLifecycleState((v as PolicyLifecycleState) ?? "DRAFT")} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={8} verticalSpacing={8}>
                <AppTextInput clearable label="Rule expression" description="Boolean policy expression evaluated against workload manifests" required {...FIELD_RULES.policyRule} value={ruleExpression} onChange={(e) => setRuleExpression(e.currentTarget.value)} />
                <AppTextInput clearable label="Description" description="Summary explaining why this control is enforced" value={description} onChange={(e) => setDescription(e.currentTarget.value)} />
              </SimpleGrid>
              <Group justify="space-between" wrap="wrap" gap={8} pt={10} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <AppSwitch compact label="Allow policy exceptions" description="Permit time-bounded approved exceptions for specific workloads" checked={exceptable} onChange={(e) => setExceptable(e.currentTarget.checked)} />
                <AppButton type="submit" loading={busy}>Create policy</AppButton>
              </Group>
            </Stack>
          </form>
        </Stack>
      </Paper>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Active policies"
            count={policies.length}
            icon={<IconShieldCheck size={15} aria-hidden="true" />}
            actions={
              <Group gap={8} wrap="wrap">
                <AppButton intent="secondary" compact loading={busy} onClick={() => void handleAuditScan()}>Run audit scan</AppButton>
                <AppButton intent="secondary" compact loading={busy} onClick={() => void runAction(() => api.reconcileExceptions(token), "Expired exceptions reconciled.")}>Reconcile exceptions</AppButton>
                <AppButton intent="secondary" compact onClick={() => void load()}>Refresh</AppButton>
              </Group>
            }
          />

          <Table.ScrollContainer minWidth={720}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Policy</Table.Th>
                  <Table.Th>External ID</Table.Th>
                  <Table.Th>Point</Table.Th>
                  <Table.Th>Severity</Table.Th>
                  <Table.Th>Lifecycle</Table.Th>
                  <Table.Th ta="right">Actions</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {policies.map((p) => {
                  const next = NEXT_EVENT[p.LifecycleState];
                  return (
                    <Table.Tr key={p.ID}>
                      <Table.Td>{p.Name}</Table.Td>
                      <Table.Td><Code className="tabular-nums">{p.ExternalID}</Code></Table.Td>
                      <Table.Td><Code>{p.EnforcementPoint}</Code></Table.Td>
                      <Table.Td><Badge size="xs" variant="light" color={severityColor(p.Severity)}>{p.Severity}</Badge></Table.Td>
                      <Table.Td><Badge size="xs" variant="dot" color={LIFECYCLE_COLOR[p.LifecycleState]}>{p.LifecycleState}</Badge></Table.Td>
                      <Table.Td ta="right">
                        <Group gap={8} justify="flex-end" wrap="nowrap">
                          {next && (
                            <AppButton compact intent="secondary" loading={busy} onClick={() => void runAction(() => api.transitionLifecycle(token, p.ID, next.event, 0), `${p.Name} transitioned.`)}>
                              {next.label}
                            </AppButton>
                          )}
                          {p.LifecycleState !== "ROLLED_BACK" && p.LifecycleState !== "RETIRED" && (
                            <AppButton
                              compact
                              intent="subtle"
                              color="orange"
                              loading={busy}
                              confirmTitle="Roll back policy lifecycle"
                              confirmMessage={`Roll back policy ${p.Name} to a safe non-blocking state?`}
                              confirmLabel="Roll back policy"
                              onClick={() => void runAction(() => api.transitionLifecycle(token, p.ID, "ROLLBACK", 0), `${p.Name} rolled back.`)}
                            >
                              Rollback
                            </AppButton>
                          )}
                          <AppButton compact intent="ghost" onClick={() => void loadViolations(p)}>Violations / Exception</AppButton>
                        </Group>
                      </Table.Td>
                    </Table.Tr>
                  );
                })}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!policies.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No policies registered for this tenant.</Alert>}
          {nextCursor && <AppButton compact intent="secondary" w="fit-content" onClick={() => void load(nextCursor)}>Load more</AppButton>}
        </Stack>
      </Paper>

      {selectedPolicy && (
        <Paper withBorder w="100%" p={16}>
          <Stack gap={16}>
            <SectionHeader
              title={`Violations & Exceptions for ${selectedPolicy.Name}`}
              count={violations.length}
              icon={<IconAlertTriangle size={15} aria-hidden="true" />}
              actions={<AppButton compact intent="secondary" onClick={() => setSelectedPolicy(null)}>Close</AppButton>}
            />
            <Table.ScrollContainer minWidth={640}>
              <Table>
                <Table.Thead><Table.Tr><Table.Th>Workload</Table.Th><Table.Th>Namespace</Table.Th><Table.Th>Status</Table.Th><Table.Th>Message</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr></Table.Thead>
                <Table.Tbody>
                  {violations.map((v) => (
                    <Table.Tr key={v.id}>
                      <Table.Td><Code>{v.workloadId}</Code></Table.Td>
                      <Table.Td>{v.namespace}</Table.Td>
                      <Table.Td><Badge size="xs" color={v.status === "RESOLVED" ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>{v.status}</Badge></Table.Td>
                      <Table.Td>{v.message}</Table.Td>
                      <Table.Td ta="right">
                        {v.status === "ACTIVE" && (
                          <Group gap={UI_SPACE.sm} justify="flex-end" wrap="nowrap">
                            {selectedPolicy.Exceptable && (
                              <AppButton compact intent="subtle" onClick={() => { setExcWorkload(v.workloadId); setExcNamespace(v.namespace); }}>
                                Use for exception
                              </AppButton>
                            )}
                            <AppButton compact intent="subtle" onClick={() => void runAction(() => api.resolveViolation(token, selectedPolicy.ID, v.id, v.version), "Violation resolved.")}>
                              Resolve
                            </AppButton>
                          </Group>
                        )}
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
            {!violations.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No active violations for this policy.</Alert>}
            <form onSubmit={(e) => void handleRequestException(e)}>
              <Stack gap={8}>
                <SimpleGrid cols={{ base: 1, sm: 2, md: 4 }} spacing={8} verticalSpacing={8}>
                  <RefInput label="Workload name" description="Workload receiving the temporary policy exception" required {...FIELD_RULES.policyWorkload} value={excWorkload} onChange={(e) => setExcWorkload(e.currentTarget.value)} />
                  <RefInput label="Namespace" description="Namespace containing the exempted workload" required {...FIELD_RULES.policyNamespace} value={excNamespace} onChange={(e) => setExcNamespace(e.currentTarget.value)} />
                  <RefInput label="Approver ID" description="Security or platform approver granting the exception" required value={excApprover} onChange={(e) => setExcApprover(e.currentTarget.value)} />
                  <AppTextInput clearable label="Justification (at least 10 characters)" description="Reason and compensating control supporting this exception" required {...FIELD_RULES.policyJustification} value={excJustification} onChange={(e) => setExcJustification(e.currentTarget.value)} />
                </SimpleGrid>
                <Group justify="flex-end" wrap="wrap" gap={8}>
                  <AppButton type="submit" loading={busy}>Grant exception</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
      )}

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader title="Admission evaluation" icon={<IconShieldCheck size={15} aria-hidden="true" />} />
          <form onSubmit={(e) => void handleEvaluate(e)}>
            <Stack gap={8}>
              <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={8} verticalSpacing={8}>
                <RefInput label="Namespace" description="Target namespace simulated for admission evaluation" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
                <RefInput label="Workload name" description="Workload identifier tested against active policies" required value={workloadId} onChange={(e) => setWorkloadId(e.currentTarget.value)} />
                <AppTextInput clearable label="Caller role" description="Role identity submitting the admission request" required value={callerRole} onChange={(e) => setCallerRole(e.currentTarget.value)} />
              </SimpleGrid>
              <AppTextarea clearable copyable label="Resource manifest JSON" description="Workload configuration payload in JavaScript Object Notation" required error={manifestError} autosize minRows={2} value={resourceJson} onChange={(e) => setResourceJson(e.currentTarget.value)} />
              <Group justify="flex-end" gap={8}>
                <AppButton type="submit" loading={busy}>Evaluate admission</AppButton>
              </Group>
            </Stack>
          </form>
          {verdict && (
            <Paper
              withBorder
              p={16}
              radius="lg"
              bg="var(--bg-surface)"
              style={{
                borderLeft: `3px solid var(--mantine-color-${verdict.allowed ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}-6)`
              }}
            >
              <Stack gap={12}>
                <Group justify="space-between" wrap="wrap" gap={8}>
                  <Text size="sm" fw={600} c="var(--text-primary)" style={{ letterSpacing: "-0.015em" }}>
                    {verdict.allowed ? "Admission Allowed" : "Admission Denied"}
                  </Text>
                  <Badge size="xs" radius="sm" variant="dot" color={verdict.allowed ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>
                    {verdict.allowed ? "Allowed" : "Denied"}
                  </Badge>
                </Group>
                <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={8} verticalSpacing={8}>
                  <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                    <Stack gap={4}>
                      <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Evaluated rules</Text>
                      <Text fz={20} lh={1.2} fw={600} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{verdict.evaluatedRuleCount}</Text>
                    </Stack>
                  </Paper>
                  <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                    <Stack gap={4}>
                      <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Violations</Text>
                      <Text fz={20} lh={1.2} fw={600} c={(verdict.violations ?? []).length > 0 ? THEME_STATUS_COLOR.danger : THEME_STATUS_COLOR.ok} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{(verdict.violations ?? []).length}</Text>
                    </Stack>
                  </Paper>
                  <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                    <Stack gap={4}>
                      <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Warnings</Text>
                      <Text fz={20} lh={1.2} fw={600} c={(verdict.warnings ?? []).length > 0 ? THEME_STATUS_COLOR.warn : "var(--text-primary)"} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{(verdict.warnings ?? []).length}</Text>
                    </Stack>
                  </Paper>
                </SimpleGrid>
                {verdict.denialReason && <Text size="sm" fw={500} c="var(--text-primary)">{verdict.denialReason}</Text>}
              </Stack>
            </Paper>
          )}
          {scanReport && <AuditScanReportPanel report={scanReport} />}
        </Stack>
      </Paper>
    </Stack>
  );
}
