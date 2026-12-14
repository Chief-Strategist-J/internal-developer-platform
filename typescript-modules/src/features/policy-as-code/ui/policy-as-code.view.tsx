"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Code, Group, Paper, ScrollArea, Select, SimpleGrid, Stack, Switch, Table, Text, Textarea, TextInput, Title } from "@mantine/core";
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

const LIFECYCLE_COLOR: Record<PolicyLifecycleState, string> = {
  DRAFT: "gray",
  CI_ONLY: "olive",
  AUDIT: "orange",
  WARN: "yellow",
  DENY: "green",
  ROLLED_BACK: "orange",
  RETIRED: "red"
};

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
  const [detectionPair, setDetectionPair] = useState("DET-01");
  const [exceptable, setExceptable] = useState(true);

  const [namespace, setNamespace] = useState("payments-prod");
  const [workloadId, setWorkloadId] = useState("payments-api");
  const [callerRole, setCallerRole] = useState("Developer");
  const [resourceJson, setResourceJson] = useState('{"privileged":true}');
  const [verdict, setVerdict] = useState<AdmissionVerdict | null>(null);
  const [scanReport, setScanReport] = useState<AuditScanReport | null>(null);

  const [selectedPolicy, setSelectedPolicy] = useState<PolicyRecord | null>(null);
  const [violations, setViolations] = useState<readonly PolicyViolationRecord[]>([]);
  const [excWorkload, setExcWorkload] = useState("");
  const [excNamespace, setExcNamespace] = useState("");
  const [excApprover, setExcApprover] = useState("sec-admin");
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
    const res = await api.listViolations(token, policy.ID);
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
    setBusy(true);
    const res = await api.evaluateAdmission(token, {
      Namespace: namespace,
      WorkloadID: workloadId,
      CallerRole: callerRole,
      ResourceJSON: resourceJson,
      Policies: policies
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setVerdict(res.data);
  };

  const handleAuditScan = async () => {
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

  return (
    <Stack>
      {notice && <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>{notice.text}</Alert>}

      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>New policy</Title>
          <form onSubmit={(e) => void handleCreate(e)}>
            <Stack gap="sm">
              <SimpleGrid cols={{ base: 1, sm: 3 }}>
                <TextInput label="External ID" placeholder="SEC-01" required value={externalId} onChange={(e) => setExternalId(e.currentTarget.value)} />
                <TextInput label="Name" placeholder="Disallow privileged pods" required value={name} onChange={(e) => setName(e.currentTarget.value)} />
                <TextInput label="Detection pair" placeholder="DET-01" required value={detectionPair} onChange={(e) => setDetectionPair(e.currentTarget.value)} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 2, md: 4 }}>
                <Select label="Source" data={["API", "GIT", "SYSTEM"]} value={source} onChange={(v) => setSource((v as PolicySource) ?? "API")} />
                <Select label="Enforcement" data={["CEL", "PSA", "PC", "BA", "ORG", "CI", "ACD"]} value={enforcementPoint} onChange={(v) => setEnforcementPoint((v as EnforcementPoint) ?? "CEL")} />
                <Select label="Severity" data={["CRITICAL", "HIGH", "MEDIUM", "ADVISORY"]} value={severity} onChange={(v) => setSeverity((v as PolicySeverity) ?? "HIGH")} />
                <Select label="Initial state" data={["DRAFT", "CI_ONLY", "AUDIT", "WARN", "DENY"]} value={lifecycleState} onChange={(v) => setLifecycleState((v as PolicyLifecycleState) ?? "DRAFT")} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <TextInput label="Rule expression" required value={ruleExpression} onChange={(e) => setRuleExpression(e.currentTarget.value)} />
                <TextInput label="Description" value={description} onChange={(e) => setDescription(e.currentTarget.value)} />
              </SimpleGrid>
              <Group justify="space-between" wrap="wrap" gap="sm">
                <Switch label="Allow policy exceptions" checked={exceptable} onChange={(e) => setExceptable(e.currentTarget.checked)} />
                <Button type="submit" loading={busy}>Create policy</Button>
              </Group>
            </Stack>
          </form>
        </Stack>
      </Paper>

      <Paper withBorder p="md">
        <Stack gap="sm">
          <Group justify="space-between" wrap="wrap" gap="sm">
            <Title order={4}>Active policies ({policies.length})</Title>
            <Group gap="xs" wrap="wrap">
              <Button variant="default" size="xs" loading={busy} onClick={() => void handleAuditScan()}>Run audit scan</Button>
              <Button variant="default" size="xs" loading={busy} onClick={() => void runAction(() => api.reconcileExceptions(token), "Expired exceptions reconciled.")}>Reconcile exceptions</Button>
              <Button variant="default" size="xs" onClick={() => void load()}>Refresh</Button>
            </Group>
          </Group>

          <Table.ScrollContainer minWidth={720}>
            <Table striped>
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
                      <Table.Td><Code style={{ fontVariantNumeric: "tabular-nums" }}>{p.ExternalID}</Code></Table.Td>
                      <Table.Td><Code>{p.EnforcementPoint}</Code></Table.Td>
                      <Table.Td><Badge size="xs" variant="light" color={p.Severity === "CRITICAL" ? "red" : p.Severity === "HIGH" ? "orange" : "olive"}>{p.Severity}</Badge></Table.Td>
                      <Table.Td><Badge size="xs" variant="dot" color={LIFECYCLE_COLOR[p.LifecycleState]}>{p.LifecycleState}</Badge></Table.Td>
                      <Table.Td ta="right">
                        <Group gap="xs" justify="flex-end" wrap="nowrap">
                          {next && (
                            <Button size="compact-xs" variant="default" loading={busy} onClick={() => void runAction(() => api.transitionLifecycle(token, p.ID, next.event, 0), `${p.Name} transitioned.`)}>
                              {next.label}
                            </Button>
                          )}
                          {p.LifecycleState !== "ROLLED_BACK" && p.LifecycleState !== "RETIRED" && (
                            <Button size="compact-xs" variant="light" color="orange" loading={busy} onClick={() => void runAction(() => api.transitionLifecycle(token, p.ID, "ROLLBACK", 0), `${p.Name} rolled back.`)}>
                              Rollback
                            </Button>
                          )}
                          <Button size="compact-xs" variant="subtle" onClick={() => void loadViolations(p)}>Violations / Exception</Button>
                        </Group>
                      </Table.Td>
                    </Table.Tr>
                  );
                })}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!policies.length && <Alert variant="light" color="gray">No policies registered for this tenant.</Alert>}
          {nextCursor && <Button variant="default" w="fit-content" onClick={() => void load(nextCursor)}>Load more</Button>}
        </Stack>
      </Paper>

      {selectedPolicy && (
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={4}>Violations &amp; Exceptions for {selectedPolicy.Name}</Title>
            <Table.ScrollContainer minWidth={640}>
              <Table striped>
                <Table.Thead><Table.Tr><Table.Th>Workload</Table.Th><Table.Th>Namespace</Table.Th><Table.Th>Status</Table.Th><Table.Th>Message</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr></Table.Thead>
                <Table.Tbody>
                  {violations.map((v) => (
                    <Table.Tr key={v.id}>
                      <Table.Td><Code>{v.workloadId}</Code></Table.Td>
                      <Table.Td>{v.namespace}</Table.Td>
                      <Table.Td><Badge size="xs" color={v.status === "RESOLVED" ? "green" : "red"}>{v.status}</Badge></Table.Td>
                      <Table.Td>{v.message}</Table.Td>
                      <Table.Td ta="right">
                        {v.status === "ACTIVE" && (
                          <Button size="compact-xs" variant="light" onClick={() => void runAction(() => api.resolveViolation(token, selectedPolicy.ID, v.id, v.version), "Violation resolved.")}>
                            Resolve
                          </Button>
                        )}
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
            {!violations.length && <Alert variant="light" color="gray">No active violations for this policy.</Alert>}
            <form onSubmit={(e) => void handleRequestException(e)}>
              <SimpleGrid cols={{ base: 1, sm: 2, md: 4 }}>
                <TextInput label="Workload ID" required value={excWorkload} onChange={(e) => setExcWorkload(e.currentTarget.value)} />
                <RefInput label="Namespace" required value={excNamespace} onChange={(e) => setExcNamespace(e.currentTarget.value)} />
                <TextInput label="Approver ID" required value={excApprover} onChange={(e) => setExcApprover(e.currentTarget.value)} />
                <TextInput label="Justification (10+ chars)" required value={excJustification} onChange={(e) => setExcJustification(e.currentTarget.value)} />
              </SimpleGrid>
              <Group justify="flex-end" wrap="wrap" gap="xs" mt="xs">
                <Button variant="default" onClick={() => setSelectedPolicy(null)}>Close</Button>
                <Button type="submit" loading={busy}>Grant exception</Button>
              </Group>
            </form>
          </Stack>
        </Paper>
      )}

      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>Admission evaluation</Title>
          <form onSubmit={(e) => void handleEvaluate(e)}>
            <Stack gap="sm">
              <SimpleGrid cols={{ base: 1, sm: 3 }}>
                <RefInput label="Namespace" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
                <TextInput label="Workload ID" required value={workloadId} onChange={(e) => setWorkloadId(e.currentTarget.value)} />
                <TextInput label="Caller role" required value={callerRole} onChange={(e) => setCallerRole(e.currentTarget.value)} />
              </SimpleGrid>
              <Textarea label="Resource manifest JSON" required autosize minRows={2} value={resourceJson} onChange={(e) => setResourceJson(e.currentTarget.value)} />
              <Group justify="flex-end">
                <Button type="submit" loading={busy}>Evaluate admission</Button>
              </Group>
            </Stack>
          </form>
          {verdict && (
            <Alert mt="sm" color={verdict.allowed ? "green" : "red"} title={verdict.allowed ? "Admission Allowed" : "Admission Denied"}>
              <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>Evaluated {verdict.evaluatedRuleCount} rules · Violations: {verdict.violations.length} · Warnings: {verdict.warnings.length}</Text>
              {verdict.denialReason && <Text size="sm" fw={600}>{verdict.denialReason}</Text>}
            </Alert>
          )}
          {scanReport && (
            <Alert mt="sm" color="olive" title="Audit scan report">
              <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>Scanned {scanReport.totalWorkloadsScanned} workloads against {scanReport.totalPoliciesEvaluated} policies in {scanReport.durationMs}ms · Findings: {scanReport.findings.length}</Text>
              {scanReport.findings.length > 0 && (
                <ScrollArea.Autosize mah={240} mt="xs">
                  <Code block>{JSON.stringify(scanReport.findings, null, 2)}</Code>
                </ScrollArea.Autosize>
              )}
            </Alert>
          )}
        </Stack>
      </Paper>
    </Stack>
  );
}
