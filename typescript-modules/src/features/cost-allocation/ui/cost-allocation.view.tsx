"use client";

import { FIELD_RULES } from "../../../shared/field-rules";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { Alert, Badge, Code, Grid, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { IconCoins, IconRefresh, IconRocket } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { AppAutocomplete, AppSelect, AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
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
import { RefInput } from "../../../shared/ui/ref-input";

const STATE_COLOR: Record<StatementState, string> = {
  DRAFT: "gray",
  RECONCILED: "olive",
  PROVISIONAL: "yellow",
  BLOCKED: "red",
  PUBLISHED: "green"
};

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
  const [invoiceMonth, setInvoiceMonth] = useState(() => new Date().toISOString().slice(0, 7));
  const [source, setSource] = useState<SourceKind>("EXPORT");
  const [platformCostCenter, setPlatformCostCenter] = useState("");
  const [ruleVersion, setRuleVersion] = useState("v1");
  const [idleSpread, setIdleSpread] = useState<IdleSpread>("BY_REQUEST_SHARE");
  const [invoiceNetMinor, setInvoiceNetMinor] = useState("");
  const [currency, setCurrency] = useState("USD");
  const [linesJson, setLinesJson] = useState("");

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
    const billed = res.data[0]?.currency;
    if (billed) setCurrency(billed);
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const isJsonArray = (text: string): boolean => {
    try {
      return Array.isArray(JSON.parse(text));
    } catch {
      return false;
    }
  };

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
    const effectiveRunId = runId.trim() || `run_${newIdempotencyKey().slice(0, 8)}`;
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
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Published statement lines"
            count={lines.length}
            icon={<IconCoins size={15} aria-hidden="true" />}
            actions={
              <AppButton intent="secondary" compact leftSection={<IconRefresh size={12} aria-hidden="true" />} onClick={() => void load()}>
                Refresh
              </AppButton>
            }
          />

          <Table.ScrollContainer minWidth={720}>
            <Table>
              <Table.Thead>
                <Table.Tr><Table.Th>Kind</Table.Th><Table.Th>Service</Table.Th><Table.Th>Cost center</Table.Th><Table.Th>Invoice month</Table.Th><Table.Th>Cost type</Table.Th><Table.Th ta="right">Net minor</Table.Th><Table.Th>Currency</Table.Th></Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {lines.map((line, idx) => (
                  <Table.Tr key={`${line.serviceId}-${line.costType}-${idx}`}>
                    <Table.Td><Badge size="xs" variant="light">{line.kind}</Badge></Table.Td>
                    <Table.Td>{line.serviceId || "—"}</Table.Td>
                    <Table.Td><Code>{line.costCenter}</Code></Table.Td>
                    <Table.Td className="tabular-nums">{line.invoiceMonth}</Table.Td>
                    <Table.Td>{line.costType}</Table.Td>
                    <Table.Td ta="right" className="tabular-nums">{line.netMinor}</Table.Td>
                    <Table.Td>{line.currency}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!lines.length && <Alert variant="light" color="gray">No published statement lines for your tenant yet.</Alert>}
        </Stack>
      </Paper>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader title="Inspect, replay, or publish a run (operator)" icon={<IconRocket size={15} aria-hidden="true" />} />
          <Grid gap={8} align="flex-end">
            <Grid.Col span={{ base: 12, sm: 7 }}>
              <RefInput clearable label="Run ID" description="Identifier of the cost allocation run to fetch, replay, or publish" value={lookupRunId} onChange={(e) => setLookupRunId(e.currentTarget.value)} />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 5 }}>
              <Group gap={8} justify="flex-end" wrap="wrap">
                <AppButton intent="secondary" loading={busy} disabled={!lookupRunId.trim()} onClick={() => void handleInspectRun(lookupRunId)}>Fetch run</AppButton>
                <AppButton intent="secondary" loading={busy} disabled={!lookupRunId.trim()} onClick={() => void handleReplay(lookupRunId.trim())}>Replay</AppButton>
                <AppButton
                  loading={busy}
                  disabled={!lookupRunId.trim()}
                  confirmTitle="Publish cost allocation statement"
                  confirmMessage="Publish this cost allocation run as an immutable tenant billing statement?"
                  confirmLabel="Publish statement"
                  onClick={() => void handlePublish(lookupRunId.trim())}
                >
                  Publish
                </AppButton>
              </Group>
            </Grid.Col>
          </Grid>
          {lastAllocation && (
            <Alert color={STATE_COLOR[lastAllocation.state]} title={`Run ${lastAllocation.runId} — ${lastAllocation.state}`}>
              <Text size="sm" className="tabular-nums">Allocated: {lastAllocation.allocatedMinor} {lastAllocation.currency} · Invoice: {lastAllocation.invoiceMinor} · Diff: {lastAllocation.differenceMinor} · Violations: {(lastAllocation.violations ?? []).length}</Text>
              <Text size="xs" c="dimmed" ff="monospace" className="tabular-nums" style={{ overflowWrap: "anywhere" }}>Result hash: {lastAllocation.resultHash}</Text>
            </Alert>
          )}
          {replayReport && (
            <Alert color={replayReport.reproduced ? "green" : "red"} title={replayReport.reproduced ? "Deterministic replay verified" : "Replay mismatch"}>
              <Text size="xs" c="dimmed" ff="monospace" className="tabular-nums" style={{ overflowWrap: "anywhere" }}>Stored: {replayReport.storedHash} · Replay: {replayReport.replayHash}</Text>
            </Alert>
          )}
          {inspectedRun && (
            <Text size="sm" c="dimmed" className="tabular-nums">Input source: {inspectedRun.input.source} · Input lines: {(inspectedRun.input.lines ?? []).length}</Text>
          )}
        </Stack>
      </Paper>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader title="Create allocation run (operator)" icon={<IconCoins size={15} aria-hidden="true" />} />
          <form onSubmit={(e) => void handleCreateRun(e)}>
            <Stack gap={8}>
              <SimpleGrid cols={{ base: 1, sm: 2, md: 4 }} spacing={8} verticalSpacing={8}>
                <AppTextInput clearable label="Run ID (optional)" description="Custom identifier for the run; leave blank to auto-generate" placeholder="auto-generated" value={runId} onChange={(e) => setRunId(e.currentTarget.value)} />
                <AppTextInput clearable label="Invoice month" description="Billing period in year-month format for reconciliation" required {...FIELD_RULES.month} value={invoiceMonth} onChange={(e) => setInvoiceMonth(e.currentTarget.value)} />
                <AppSelect searchable label="Source" description="Whether input billing lines come from cloud exports or estimates" data={["EXPORT", "ESTIMATE"]} value={source} onChange={(v) => setSource((v as SourceKind) ?? "EXPORT")} />
                <AppAutocomplete label="Platform cost center" description="Fallback cost center receiving unallocated shared costs" required data={[...new Set(lines.map((l) => l.costCenter).filter(Boolean))]} value={platformCostCenter} onChange={setPlatformCostCenter} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 2, md: 4 }} spacing={8} verticalSpacing={8}>
                <AppTextInput clearable label="Rule version" description="Allocation rule set version applied to this run" required value={ruleVersion} onChange={(e) => setRuleVersion(e.currentTarget.value)} />
                <AppSelect searchable label="Idle spread" description="Method used to distribute idle cluster capacity costs" data={["BY_REQUEST_SHARE", "PLATFORM"]} value={idleSpread} onChange={(v) => setIdleSpread((v as IdleSpread) ?? "BY_REQUEST_SHARE")} />
                <AppTextInput clearable label="Invoice net minor" description="Total net invoice amount in minor currency units" required {...FIELD_RULES.minorAmount} value={invoiceNetMinor} onChange={(e) => setInvoiceNetMinor(e.currentTarget.value)} />
                <AppAutocomplete label="Currency" description="Three-letter currency code for the invoice amounts" required {...FIELD_RULES.currency} data={[...new Set(lines.map((l) => l.currency).filter(Boolean))]} value={currency} onChange={setCurrency} />
              </SimpleGrid>
              <AppTextarea clearable copyable label="Billing lines JSON" required error={linesJson.trim() !== "" && !isJsonArray(linesJson) ? "Enter a JSON array." : undefined} description="Structured usage and credit records in JavaScript Object Notation" autosize minRows={4} value={linesJson} onChange={(e) => setLinesJson(e.currentTarget.value)} />
              <Group justify="flex-end" gap={8}><AppButton type="submit" loading={busy}>Run allocation</AppButton></Group>
            </Stack>
          </form>
        </Stack>
      </Paper>
    </Stack>
  );
}
