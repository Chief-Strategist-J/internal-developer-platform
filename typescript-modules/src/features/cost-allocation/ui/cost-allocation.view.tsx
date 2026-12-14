"use client";

import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Fieldset, Group, Select, SimpleGrid, Stack, Table, Text, Textarea, TextInput } from "@mantine/core";
import {
  Allocation,
  AllocationRun,
  CostAllocationHttpAdapter,
  IdleSpread,
  ReplayReport,
  SourceKind,
  StatementLine,
  StatementState
} from "../adapter/cost-allocation.adapter";

const STATE_COLOR: Record<StatementState, string> = {
  DRAFT: "gray",
  RECONCILED: "olive",
  PROVISIONAL: "yellow",
  BLOCKED: "red",
  PUBLISHED: "green"
};

const DEFAULT_LINES_JSON = JSON.stringify([
  {
    id: "line-1",
    usageMonth: "2026-12",
    invoiceMonth: "2026-12",
    projectId: "proj-core",
    costType: "NODE_COMPUTE",
    namespace: "payments-prod",
    labels: { owner: "platform", "cost-center": "CC-100" },
    costMinor: "10000",
    creditsMinor: "0",
    currency: "USD"
  }
], null, 2);

export function CostAllocationViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new CostAllocationHttpAdapter(baseUrl), [baseUrl]);
  const [lines, setLines] = useState<readonly StatementLine[]>([]);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [lookupRunId, setLookupRunId] = useState("");
  const [inspectedRun, setInspectedRun] = useState<AllocationRun | null>(null);
  const [lastAllocation, setLastAllocation] = useState<Allocation | null>(null);
  const [replayReport, setReplayReport] = useState<ReplayReport | null>(null);

  const [runId, setRunId] = useState("");
  const [invoiceMonth, setInvoiceMonth] = useState("2026-12");
  const [source, setSource] = useState<SourceKind>("EXPORT");
  const [platformCostCenter, setPlatformCostCenter] = useState("CC-PLATFORM");
  const [ruleVersion, setRuleVersion] = useState("v1");
  const [idleSpread, setIdleSpread] = useState<IdleSpread>("BY_REQUEST_SHARE");
  const [invoiceNetMinor, setInvoiceNetMinor] = useState("10000");
  const [currency, setCurrency] = useState("USD");
  const [linesJson, setLinesJson] = useState(DEFAULT_LINES_JSON);

  const load = useCallback(async () => {
    if (!token) {
      setLines([]);
      return;
    }
    const res = await api.listPublishedLines(token);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setLines(res.data);
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleCreateRun = async (e: React.FormEvent) => {
    e.preventDefault();
    let parsedLines: unknown;
    try {
      parsedLines = JSON.parse(linesJson);
    } catch {
      setNotice({ ok: false, text: "Billing lines JSON is invalid." });
      return;
    }
    if (!Array.isArray(parsedLines)) {
      setNotice({ ok: false, text: "Billing lines JSON must be an array." });
      return;
    }
    setBusy(true);
    const effectiveRunId = runId.trim() || `run_${crypto.randomUUID().slice(0, 8)}`;
    const res = await api.createRun(token, {
      runId: effectiveRunId,
      invoiceMonth,
      source,
      lines: parsedLines,
      requests: [],
      projects: [],
      ruleSets: [{ version: ruleVersion, effectiveFrom: `${invoiceMonth}-01`, basis: "REQUESTS", idleSpread }],
      invoice: { invoiceMonth, netMinor: invoiceNetMinor, currency },
      catalog: { owners: ["platform"], costCenters: [platformCostCenter, "CC-100"] },
      platformCostCenter,
      exportGapDays: []
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setLastAllocation(res.data);
    setLookupRunId(res.data.runId);
    setNotice({ ok: true, text: `Allocation run ${res.data.runId} finished in state ${res.data.state}.` });
  };

  const handleInspectRun = async (targetRunId: string) => {
    if (!targetRunId.trim()) return;
    setBusy(true);
    const res = await api.getRun(token, targetRunId.trim());
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setInspectedRun(res.data);
    setLastAllocation(res.data.result);
    setReplayReport(null);
  };

  const handleReplay = async (targetRunId: string) => {
    setBusy(true);
    const res = await api.replayRun(token, targetRunId);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setReplayReport(res.data);
    setNotice({ ok: res.data.reproduced, text: res.data.reproduced ? "Replay hash matched stored result." : "Replay hash mismatch detected!" });
  };

  const handlePublish = async (targetRunId: string) => {
    setBusy(true);
    const res = await api.publishRun(token, targetRunId);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setLastAllocation(res.data);
    setNotice({ ok: true, text: `Statement ${res.data.runId} published.` });
    await load();
  };

  if (!token) return <SignInRequired title="Sign in to view cost allocation" onSignIn={onSignIn} />;

  return (
    <Stack>
      {notice && <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>{notice.text}</Alert>}

      <Group justify="space-between">
        <Text fw={700}>Published statement lines ({lines.length})</Text>
        <Button variant="default" size="xs" onClick={() => void load()}>Refresh</Button>
      </Group>

      <Table.ScrollContainer minWidth={600}>
  <Table striped>
          <Table.Thead>
            <Table.Tr><Table.Th>Kind</Table.Th><Table.Th>Service</Table.Th><Table.Th>Cost center</Table.Th><Table.Th>Invoice month</Table.Th><Table.Th>Cost type</Table.Th><Table.Th>Net minor</Table.Th><Table.Th>Currency</Table.Th></Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {lines.map((line, idx) => (
              <Table.Tr key={`${line.serviceId}-${line.costType}-${idx}`}>
                <Table.Td><Badge variant="light">{line.kind}</Badge></Table.Td>
                <Table.Td>{line.serviceId || "—"}</Table.Td>
                <Table.Td>{line.costCenter}</Table.Td>
                <Table.Td>{line.invoiceMonth}</Table.Td>
                <Table.Td>{line.costType}</Table.Td>
                <Table.Td>{line.netMinor}</Table.Td>
                <Table.Td>{line.currency}</Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {!lines.length && <Text size="sm" c="dimmed">No published statement lines for your tenant yet.</Text>}

      <Fieldset legend="Inspect, replay, or publish a run (operator)">
        <Group align="end">
          <TextInput label="Run ID" placeholder="run_123" flex={1} value={lookupRunId} onChange={(e) => setLookupRunId(e.currentTarget.value)} />
          <Button variant="default" loading={busy} onClick={() => void handleInspectRun(lookupRunId)}>Fetch run</Button>
          <Button variant="default" loading={busy} disabled={!lookupRunId.trim()} onClick={() => void handleReplay(lookupRunId.trim())}>Replay</Button>
          <Button loading={busy} disabled={!lookupRunId.trim()} onClick={() => void handlePublish(lookupRunId.trim())}>Publish</Button>
        </Group>
        {lastAllocation && (
          <Alert mt="sm" color={STATE_COLOR[lastAllocation.state]} title={`Run ${lastAllocation.runId} — ${lastAllocation.state}`}>
            <Text size="sm">Allocated: {lastAllocation.allocatedMinor} {lastAllocation.currency} · Invoice: {lastAllocation.invoiceMinor} · Diff: {lastAllocation.differenceMinor} · Violations: {lastAllocation.violations.length}</Text>
            <Text size="xs" c="dimmed">Result hash: {lastAllocation.resultHash}</Text>
          </Alert>
        )}
        {replayReport && (
          <Alert mt="sm" color={replayReport.reproduced ? "green" : "red"} title={replayReport.reproduced ? "Deterministic replay verified" : "Replay mismatch"}>
            <Text size="xs">Stored: {replayReport.storedHash} · Replay: {replayReport.replayHash}</Text>
          </Alert>
        )}
        {inspectedRun && (
          <Text size="xs" c="dimmed" mt="xs">Input source: {inspectedRun.input.source} · Input lines: {inspectedRun.input.lines.length}</Text>
        )}
      </Fieldset>

      <Fieldset legend="Create allocation run (operator)">
        <form onSubmit={(e) => void handleCreateRun(e)}>
          <Stack gap="sm">
            <SimpleGrid cols={{ base: 1, sm: 4 }}>
              <TextInput label="Run ID (optional)" placeholder="auto-generated" value={runId} onChange={(e) => setRunId(e.currentTarget.value)} />
              <TextInput label="Invoice month" required value={invoiceMonth} onChange={(e) => setInvoiceMonth(e.currentTarget.value)} />
              <Select label="Source" data={["EXPORT", "ESTIMATE"]} value={source} onChange={(v) => setSource((v as SourceKind) ?? "EXPORT")} />
              <TextInput label="Platform cost center" required value={platformCostCenter} onChange={(e) => setPlatformCostCenter(e.currentTarget.value)} />
            </SimpleGrid>
            <SimpleGrid cols={{ base: 1, sm: 4 }}>
              <TextInput label="Rule version" required value={ruleVersion} onChange={(e) => setRuleVersion(e.currentTarget.value)} />
              <Select label="Idle spread" data={["BY_REQUEST_SHARE", "PLATFORM"]} value={idleSpread} onChange={(v) => setIdleSpread((v as IdleSpread) ?? "BY_REQUEST_SHARE")} />
              <TextInput label="Invoice net minor" required value={invoiceNetMinor} onChange={(e) => setInvoiceNetMinor(e.currentTarget.value)} />
              <TextInput label="Currency" required value={currency} onChange={(e) => setCurrency(e.currentTarget.value)} />
            </SimpleGrid>
            <Textarea label="Billing lines JSON" autosize minRows={4} value={linesJson} onChange={(e) => setLinesJson(e.currentTarget.value)} />
            <Group justify="end"><Button type="submit" loading={busy}>Run allocation</Button></Group>
          </Stack>
        </form>
      </Fieldset>
    </Stack>
  );
}
