"use client";

import React, { useEffect, useMemo, useState } from "react";
import {
  ActionIcon, Alert, Badge, Box, Button, Code, CopyButton, Fieldset, Grid, Group, Paper, ScrollArea,
  SegmentedControl, Select, Skeleton, Stack, Switch, Table, Text, Textarea, TextInput, Timeline
} from "@mantine/core";
import {
  IconAlertTriangle, IconCheck, IconCopy, IconPackage, IconPlayerPause, IconPlayerPlay, IconPlus,
  IconRefresh, IconRocket, IconSearch, IconTrash, IconX
} from "@tabler/icons-react";
import {
  BindingDraft, Branch, CiBinding, CiRun, InFlightAction, Provider, Repository, STATE_LABEL, TriggerDraft,
  Workflow, WorkflowArtifact, WorkflowDispatchDraft, WorkflowJob, WorkflowLogsResult, WorkflowRunDetail,
  WorkflowRunFilters
} from "../../models/source-control-integration.model";
import {
  formatArtifactBytes, hasProblems, isTerminal, isWorkflowRunActive, parseWorkflowInputsText,
  runTimeline, stripAnsiAndFormatLog, validateBinding, validateTrigger, validateWorkflowDispatch
} from "../../controller/source-control-integration.controller";
import { StateBadge } from "./state-badge";

const fmtDate = (v?: string): string => (v ? new Date(v).toLocaleString() : "—");

interface KeyValuePair {
  id: string;
  key: string;
  value: string;
}

export interface WorkflowExplorerPanelProps {
  workflows: readonly Workflow[];
  workflowRuns: readonly WorkflowRunDetail[];
  selectedRunId: string;
  selectedJobId?: string;
  runDetail?: WorkflowRunDetail | null;
  runJobs: readonly WorkflowJob[];
  runLogs: WorkflowLogsResult | null;
  runArtifacts: readonly WorkflowArtifact[];
  branches: readonly Branch[];
  busy: boolean;
  loadingRuns?: boolean;
  loadingDetail?: boolean;
  hasMoreRuns?: boolean;
  workflowFilters?: WorkflowRunFilters;
  inFlightActions?: readonly InFlightAction[];
  pollingPaused?: boolean;
  repo?: Repository;
  provider?: Provider;
  bindings?: readonly CiBinding[];
  runs?: readonly CiRun[];
  selectedBinding?: CiBinding;
  pickedTarget?: { ref: string; commitSha: string } | null;
  onSelectRun: (runId: string) => void;
  onSelectJob?: (runId: string, jobId: string) => void;
  onDispatch: (workflowId: string, ref: string, inputs: Readonly<Record<string, string>>) => void;
  onRerun: (runId: string) => void;
  onRerunFailed: (runId: string) => void;
  onCancel: (runId: string) => void;
  onFilterRuns?: (filters: WorkflowRunFilters) => void;
  onLoadMoreRuns?: () => void;
  onTogglePolling?: () => void;
  onSelectBinding?: (id: string) => void;
  onBindCi?: (draft: BindingDraft) => void;
  onTriggerCi?: (draft: TriggerDraft) => void;
}

export function WorkflowExplorerPanel(p: WorkflowExplorerPanelProps) {
  const [inputMode, setInputMode] = useState<"kv" | "raw">("kv");
  const [kvPairs, setKvPairs] = useState<KeyValuePair[]>([{ id: "kv-1", key: "", value: "" }]);
  const [draft, setDraft] = useState<WorkflowDispatchDraft>({ workflowId: "", ref: "", inputsText: "" });
  const [shown, setShown] = useState(false);

  const [filters, setFilters] = useState<WorkflowRunFilters>(
    p.workflowFilters ?? { workflowId: "", branch: "", status: "", event: "", sha: "" }
  );
  const [logSearch, setLogSearch] = useState("");
  const [wrapLogs, setWrapLogs] = useState(true);

  const [bindDraft, setBindDraft] = useState<BindingDraft>({ ciSystem: "", pipelineRef: "" });
  const [bindShown, setBindShown] = useState(false);
  const [trigDraft, setTrigDraft] = useState<TriggerDraft>(p.pickedTarget ?? { ref: "", commitSha: "" });
  const [trigShown, setTrigShown] = useState(false);

  useEffect(() => {
    if (!p.pickedTarget) return;
    setTrigDraft(p.pickedTarget);
    if (p.pickedTarget.ref) {
      setDraft((d) => ({ ...d, ref: p.pickedTarget!.ref }));
    }
  }, [p.pickedTarget]);

  const problems = validateWorkflowDispatch(draft, p.workflows);
  const bindProblems = validateBinding(bindDraft, p.provider?.ciSystems ?? []);
  const trigProblems = validateTrigger(trigDraft);

  const branchOptions = p.branches.map((b) => ({
    value: b.name,
    label: b.protected ? `${b.name} (protected)` : b.name
  }));
  const workflowOptions = p.workflows.map((w) => ({
    value: w.workflowId,
    label: `${w.name} (${w.state})`
  }));

  const activeRunCount = p.workflowRuns.filter(isWorkflowRunActive).length;
  const activeRunInView = p.runDetail ?? p.workflowRuns.find((r) => r.runId === p.selectedRunId);

  const collectInputs = (): Record<string, string> => {
    if (inputMode === "raw") return parseWorkflowInputsText(draft.inputsText);
    const out: Record<string, string> = {};
    for (const pair of kvPairs) {
      const k = pair.key.trim();
      if (k) out[k] = pair.value;
    }
    return out;
  };

  const formattedLogs = useMemo(() => {
    if (!p.runLogs) return [];
    return p.runLogs.entries.map((entry) => ({
      name: entry.name,
      raw: entry.content,
      lines: stripAnsiAndFormatLog(entry.content)
    }));
  }, [p.runLogs]);

  const logMatchesCount = useMemo(() => {
    const q = logSearch.trim().toLowerCase();
    if (!q) return 0;
    let count = 0;
    for (const entry of formattedLogs) {
      for (const line of entry.lines) {
        if (line.text.toLowerCase().includes(q)) count += 1;
      }
    }
    return count;
  }, [formattedLogs, logSearch]);

  const combinedLogText = formattedLogs.map((e) => `=== ${e.name} ===\n${e.lines.map((l) => l.text).join("\n")}`).join("\n\n");

  return (
    <Stack gap="md">
      {(activeRunCount > 0 || (p.inFlightActions && p.inFlightActions.length > 0)) && (
        <Alert
          role="status"
          color="olive"
          variant="light"
          icon={<IconRocket size={15} aria-hidden="true" />}
        >
          <Group justify="space-between" wrap="wrap">
            <Stack gap={2}>
              <Text size="xs" fw={600}>
                {activeRunCount > 0
                  ? `${activeRunCount} workflow run(s) in progress — live 10s polling ${p.pollingPaused ? "paused" : "active"}.`
                  : "Tracking in-flight workflow operation outcomes."}
              </Text>
              {p.inFlightActions && p.inFlightActions.length > 0 && (
                <Group gap="xs" wrap="wrap">
                  {p.inFlightActions.slice(0, 4).map((a) => (
                    <Badge key={a.operationId} size="xs" variant="outline">
                      {a.kind}: {a.status} ({a.operationId.slice(0, 8)})
                    </Badge>
                  ))}
                </Group>
              )}
            </Stack>
            {p.onTogglePolling && (
              <Button
                size="xs"
                variant="default"
                leftSection={p.pollingPaused ? <IconPlayerPlay size={12} aria-hidden="true" /> : <IconPlayerPause size={12} aria-hidden="true" />}
                onClick={p.onTogglePolling}
              >
                {p.pollingPaused ? "Resume polling" : "Pause polling"}
              </Button>
            )}
          </Group>
        </Alert>
      )}

      <Paper withBorder p="sm" bg="var(--bg-surface-elevated)">
        <Group justify="space-between" mb="xs" wrap="wrap">
          <Text fw={600} size="sm">Dispatch GitHub workflow</Text>
          <SegmentedControl
            size="xs"
            value={inputMode}
            onChange={(v) => setInputMode(v as "kv" | "raw")}
            data={[
              { value: "kv", label: "Key-Value Builder" },
              { value: "raw", label: "KEY=VALUE Text" }
            ]}
          />
        </Group>
        <form
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            setShown(true);
            if (!hasProblems(problems)) p.onDispatch(draft.workflowId, draft.ref, collectInputs());
          }}
        >
          <Stack gap="sm">
            <Grid gutter="sm" align="flex-start">
              <Grid.Col span={{ base: 12, sm: 6 }}>
                <Select
                  size="xs"
                  w="100%"
                  label="Workflow"
                  required
                  searchable
                  error={shown ? problems.workflowId : undefined}
                  data={workflowOptions}
                  value={draft.workflowId || null}
                  onChange={(v) => setDraft({ ...draft, workflowId: v ?? "" })}
                />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 6 }}>
                <Select
                  size="xs"
                  w="100%"
                  label="Ref"
                  required
                  searchable
                  error={shown ? problems.ref : undefined}
                  data={branchOptions}
                  value={draft.ref || null}
                  onChange={(v) => setDraft({ ...draft, ref: v ?? "" })}
                />
              </Grid.Col>
            </Grid>

            {inputMode === "kv" ? (
              <Stack gap="xs">
                {kvPairs.map((pair, idx) => (
                  <Grid key={pair.id} gutter="xs" align="flex-start">
                    <Grid.Col span={{ base: 12, sm: 5 }}>
                      <TextInput
                        size="xs"
                        w="100%"
                        label={idx === 0 ? "Input key" : undefined}
                        aria-label={`Input key ${idx + 1}`}
                        placeholder="environment"
                        value={pair.key}
                        onChange={(e) => {
                          const v = e.currentTarget.value;
                          setKvPairs((rows) => rows.map((r) => (r.id === pair.id ? { ...r, key: v } : r)));
                        }}
                      />
                    </Grid.Col>
                    <Grid.Col span={{ base: 10, sm: 5 }}>
                      <TextInput
                        size="xs"
                        w="100%"
                        label={idx === 0 ? "Input value" : undefined}
                        aria-label={`Input value ${idx + 1}`}
                        placeholder="staging"
                        value={pair.value}
                        onChange={(e) => {
                          const v = e.currentTarget.value;
                          setKvPairs((rows) => rows.map((r) => (r.id === pair.id ? { ...r, value: v } : r)));
                        }}
                      />
                    </Grid.Col>
                    <Grid.Col span={{ base: 2, sm: 2 }}>
                      <ActionIcon
                        type="button"
                        size="input-xs"
                        variant="subtle"
                        color="red"
                        mt={idx === 0 ? 20 : 0}
                        aria-label={`Remove input row ${idx + 1}`}
                        disabled={kvPairs.length === 1}
                        onClick={() => setKvPairs((rows) => rows.filter((r) => r.id !== pair.id))}
                      >
                        <IconTrash size={14} aria-hidden="true" />
                      </ActionIcon>
                    </Grid.Col>
                  </Grid>
                ))}
                <Group justify="space-between">
                  <Button
                    type="button"
                    size="xs"
                    variant="default"
                    leftSection={<IconPlus size={12} aria-hidden="true" />}
                    onClick={() => setKvPairs((rows) => [...rows, { id: `kv-${rows.length + 1}-${Date.now()}`, key: "", value: "" }])}
                  >
                    Add input
                  </Button>
                  <Button type="submit" size="xs" loading={p.busy}>Dispatch workflow</Button>
                </Group>
              </Stack>
            ) : (
              <Stack gap="xs">
                <Textarea
                  size="xs"
                  w="100%"
                  label="Dispatch inputs (KEY=VALUE per line)"
                  placeholder="env=staging"
                  value={draft.inputsText}
                  onChange={(e) => setDraft({ ...draft, inputsText: e.currentTarget.value })}
                />
                <Group justify="flex-end">
                  <Button type="submit" size="xs" loading={p.busy}>Dispatch workflow</Button>
                </Group>
              </Stack>
            )}
          </Stack>
        </form>
      </Paper>

      <Paper withBorder p="sm">
        <Grid columns={24} gutter="xs" align="flex-end" mb="sm">
          <Grid.Col span={{ base: 24, sm: 12, md: 5 }}>
            <Select
              size="xs"
              w="100%"
              label="Workflow filter"
              clearable
              data={workflowOptions}
              value={filters.workflowId || null}
              onChange={(v) => setFilters({ ...filters, workflowId: v ?? "" })}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 24, sm: 12, md: 5 }}>
            <Select
              size="xs"
              w="100%"
              label="Branch filter"
              clearable
              searchable
              data={branchOptions}
              value={filters.branch || null}
              onChange={(v) => setFilters({ ...filters, branch: v ?? "" })}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 8, md: 4 }}>
            <Select
              size="xs"
              w="100%"
              label="Status filter"
              clearable
              data={["queued", "in_progress", "completed", "waiting"]}
              value={filters.status || null}
              onChange={(v) => setFilters({ ...filters, status: v ?? "" })}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 8, md: 4 }}>
            <TextInput
              size="xs"
              w="100%"
              label="Event filter"
              placeholder="push"
              value={filters.event}
              onChange={(e) => setFilters({ ...filters, event: e.currentTarget.value })}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 8, md: 3 }}>
            <TextInput
              size="xs"
              w="100%"
              label="Commit SHA"
              placeholder="sha"
              value={filters.sha}
              onChange={(e) => setFilters({ ...filters, sha: e.currentTarget.value })}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 24, md: 3 }}>
            {p.onFilterRuns && (
              <Button
                size="xs"
                variant="default"
                fullWidth
                onClick={() => p.onFilterRuns?.(filters)}
              >
                Filter runs
              </Button>
            )}
          </Grid.Col>
        </Grid>

        {p.loadingRuns && !p.workflowRuns.length ? (
          <Stack gap="xs"><Skeleton height={34} /><Skeleton height={34} /></Stack>
        ) : (
          <Table.ScrollContainer minWidth={720}>
            <Table striped highlightOnHover>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Run ID</Table.Th>
                  <Table.Th>Workflow</Table.Th>
                  <Table.Th>Branch / SHA</Table.Th>
                  <Table.Th>Event</Table.Th>
                  <Table.Th>Status</Table.Th>
                  <Table.Th ta="right">Actions</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {p.workflowRuns.map((r) => (
                  <Table.Tr key={r.runId}>
                    <Table.Td><code>{r.runId}</code> (#{r.runNumber})</Table.Td>
                    <Table.Td>{r.name ?? r.workflowId}</Table.Td>
                    <Table.Td>{r.headBranch ?? r.headSha.slice(0, 8)}</Table.Td>
                    <Table.Td>{r.event ?? "—"}</Table.Td>
                    <Table.Td>
                      <Badge
                        size="xs"
                        variant="light"
                        color={r.conclusion === "success" ? "green" : r.conclusion === "failure" ? "red" : isWorkflowRunActive(r) ? "olive" : "gray"}
                      >
                        {r.status}{r.conclusion ? ` / ${r.conclusion}` : ""}
                      </Badge>
                    </Table.Td>
                    <Table.Td>
                      <Group gap="xs" justify="end" wrap="nowrap">
                        <Button size="compact-xs" variant={p.selectedRunId === r.runId ? "filled" : "default"} onClick={() => p.onSelectRun(r.runId)}>
                          Inspect
                        </Button>
                        <Button size="compact-xs" variant="default" loading={p.busy} onClick={() => p.onRerun(r.runId)}>
                          Rerun
                        </Button>
                        <Button size="compact-xs" variant="default" loading={p.busy} onClick={() => p.onRerunFailed(r.runId)}>
                          Rerun failed
                        </Button>
                        {isWorkflowRunActive(r) && (
                          <Button size="compact-xs" variant="light" color="red" loading={p.busy} onClick={() => p.onCancel(r.runId)}>
                            Cancel
                          </Button>
                        )}
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
        {!p.workflowRuns.length && !p.loadingRuns && <Text size="sm" c="dimmed" mt="xs">No workflow runs discovered for this repository.</Text>}
        {p.hasMoreRuns && p.onLoadMoreRuns && (
          <Button size="xs" variant="default" mt="sm" loading={p.loadingRuns} onClick={p.onLoadMoreRuns}>
            Load more runs
          </Button>
        )}
      </Paper>

      {p.selectedRunId && (
        <Paper withBorder p="sm">
          <Group justify="space-between" mb="sm" wrap="wrap">
            <div>
              <Text fw={700} size="sm">
                Workflow run <code>{p.selectedRunId}</code>
                {activeRunInView ? ` — ${activeRunInView.name ?? activeRunInView.workflowId}` : ""}
              </Text>
              {activeRunInView && (
                <Text size="xs" c="dimmed">
                  Status: {activeRunInView.status} {activeRunInView.conclusion ? `(${activeRunInView.conclusion})` : ""} · Attempt #{activeRunInView.runAttempt}
                </Text>
              )}
            </div>
            <Group gap="xs">
              <Button size="xs" variant="default" leftSection={<IconRefresh size={12} aria-hidden="true" />} onClick={() => p.onSelectRun(p.selectedRunId)}>
                Refresh run
              </Button>
            </Group>
          </Group>

          {p.loadingDetail ? (
            <Stack gap="xs"><Skeleton height={80} /><Skeleton height={140} /></Stack>
          ) : (
            <Grid gutter="md" align="flex-start">
              <Grid.Col span={{ base: 12, lg: 5 }}>
                <Stack gap="sm">
                  <Text size="xs" fw={600}>Jobs & Steps ({p.runJobs.length})</Text>
                  <Timeline bulletSize={18} lineWidth={2}>
                    {p.runJobs.map((j) => {
                      const jobSelected = p.selectedJobId === j.jobId;
                      return (
                        <Timeline.Item
                          key={j.jobId}
                          color={j.conclusion === "success" ? "green" : j.conclusion === "failure" ? "red" : "olive"}
                          bullet={j.conclusion === "failure" ? <IconX size={10} aria-hidden="true" /> : <IconCheck size={10} aria-hidden="true" />}
                          title={
                            <Group justify="space-between" gap="xs" wrap="nowrap">
                              <Button
                                size="compact-xs"
                                miw={0}
                                variant={jobSelected ? "filled" : "subtle"}
                                onClick={() => p.onSelectJob?.(p.selectedRunId, j.jobId)}
                              >
                                <Text size="xs" truncate>{j.name} [{j.jobId}]</Text>
                              </Button>
                              <Badge size="xs" variant="outline" style={{ flexShrink: 0 }}>{j.conclusion ?? j.status}</Badge>
                            </Group>
                          }
                        >
                          <Stack gap={2} mt={4}>
                            {j.steps.map((st) => (
                              <Text key={`${j.jobId}-${st.number}`} size="xs" c="dimmed">
                                #{st.number} {st.name} — {st.status}{st.conclusion ? ` (${st.conclusion})` : ""}
                              </Text>
                            ))}
                          </Stack>
                        </Timeline.Item>
                      );
                    })}
                  </Timeline>

                  <Box>
                    <Group gap="xs" mb="xs">
                      <IconPackage size={14} aria-hidden="true" />
                      <Text size="xs" fw={600}>Artifacts metadata ({p.runArtifacts.length})</Text>
                    </Group>
                    {p.runArtifacts.length > 0 ? (
                      <Table.ScrollContainer minWidth={380}>
                        <Table withTableBorder>
                          <Table.Thead>
                            <Table.Tr><Table.Th>Artifact ID</Table.Th><Table.Th>Name</Table.Th><Table.Th ta="right">Size</Table.Th><Table.Th>Expired</Table.Th></Table.Tr>
                          </Table.Thead>
                          <Table.Tbody>
                            {p.runArtifacts.map((a) => (
                              <Table.Tr key={a.artifactId}>
                                <Table.Td><Code>{a.artifactId}</Code></Table.Td>
                                <Table.Td>{a.name}</Table.Td>
                                <Table.Td ta="right" className="tabular-nums">{formatArtifactBytes(a.sizeInBytes)}</Table.Td>
                                <Table.Td>{a.expired ? "Yes" : "No"}</Table.Td>
                              </Table.Tr>
                            ))}
                          </Table.Tbody>
                        </Table>
                      </Table.ScrollContainer>
                    ) : (
                      <Text size="xs" c="dimmed">No artifacts recorded.</Text>
                    )}
                  </Box>
                </Stack>
              </Grid.Col>

              <Grid.Col span={{ base: 12, lg: 7 }}>
                <Stack gap="xs">
                  <Grid gutter="xs" align="flex-start">
                    <Grid.Col span={{ base: 12, sm: 5 }}>
                      <Select
                        size="xs"
                        w="100%"
                        label="Job logs scope"
                        clearable
                        placeholder="All jobs"
                        data={p.runJobs.map((j) => ({ value: j.jobId, label: `${j.name} (${j.jobId})` }))}
                        value={p.selectedJobId || null}
                        onChange={(v) => p.onSelectJob?.(p.selectedRunId, v ?? "")}
                      />
                    </Grid.Col>
                    <Grid.Col span={{ base: 12, sm: 7 }}>
                      <TextInput
                        size="xs"
                        w="100%"
                        label="Search scrubbed logs"
                        placeholder="Filter lines..."
                        leftSection={<IconSearch size={12} aria-hidden="true" />}
                        rightSection={logSearch.trim() ? <Badge size="xs" variant="light">{logMatchesCount}</Badge> : undefined}
                        value={logSearch}
                        onChange={(e) => setLogSearch(e.currentTarget.value)}
                      />
                    </Grid.Col>
                  </Grid>
                  <Group justify="space-between">
                    <Switch
                      size="xs"
                      label="Wrap log lines"
                      checked={wrapLogs}
                      onChange={(e) => setWrapLogs(e.currentTarget.checked)}
                    />
                    {combinedLogText && (
                      <CopyButton value={combinedLogText}>
                        {({ copied, copy }) => (
                          <Button
                            size="xs"
                            variant="default"
                            leftSection={copied ? <IconCheck size={12} aria-hidden="true" /> : <IconCopy size={12} aria-hidden="true" />}
                            onClick={copy}
                          >
                            {copied ? "Copied logs" : "Copy logs"}
                          </Button>
                        )}
                      </CopyButton>
                    )}
                  </Group>
                  {p.runLogs?.truncated && (
                    <Alert
                      role="alert"
                      color="orange"
                      icon={<IconAlertTriangle size={15} aria-hidden="true" />}
                    >
                      Logs were truncated to stay within the configured archive/byte ceiling. Select an individual job to inspect narrower logs.
                    </Alert>
                  )}
                  {p.runLogs ? (
                    formattedLogs.map((entry) => {
                      const q = logSearch.trim().toLowerCase();
                      const filteredLines = q
                        ? entry.lines.filter((l) => l.text.toLowerCase().includes(q))
                        : entry.lines;
                      return (
                        <Box key={entry.name}>
                          <Text size="xs" fw={600} mb={4}>{entry.name}</Text>
                          <ScrollArea h={240} type="auto" style={{ border: "1px solid var(--border-subtle)", borderRadius: "var(--mantine-radius-sm)", background: "var(--bg-terminal)", color: "var(--fg-terminal)", padding: 8 }}>
                            <Box style={{ fontFamily: "var(--mantine-font-family-monospace)", fontSize: "0.75rem", whiteSpace: wrapLogs ? "pre-wrap" : "pre", fontVariantNumeric: "tabular-nums" }}>
                              {filteredLines.map((l) => (
                                <div key={`${entry.name}-${l.lineNumber}`}>
                                  <span style={{ color: "var(--fg-terminal-muted)", marginRight: 10 }}>{String(l.lineNumber).padStart(4, " ")}</span>
                                  {l.hasRedaction ? <Badge size="xs" color="orange" variant="filled" mr={6}>REDACTED</Badge> : null}
                                  <span>{l.text}</span>
                                </div>
                              ))}
                            </Box>
                          </ScrollArea>
                        </Box>
                      );
                    })
                  ) : (
                    <Text size="xs" c="dimmed">Select a run or job to stream scrubbed logs.</Text>
                  )}
                </Stack>
              </Grid.Col>
            </Grid>
          )}
        </Paper>
      )}

      {p.repo && p.bindings && p.onBindCi && p.onSelectBinding && p.onTriggerCi && (
        <Paper withBorder p="sm">
          <Stack gap="sm">
            <Text fw={600} size="sm">External CI bindings for {p.repo.owner}/{p.repo.name}</Text>
            <Fieldset legend="Bind external CI pipeline">
              <form
                noValidate
                onSubmit={(e) => {
                  e.preventDefault();
                  setBindShown(true);
                  if (!hasProblems(bindProblems)) p.onBindCi?.(bindDraft);
                }}
              >
                <Grid gutter="xs" align="flex-end">
                  <Grid.Col span={{ base: 12, sm: 4 }}>
                    <Select
                      size="xs"
                      w="100%"
                      label="CI system"
                      required
                      error={bindShown ? bindProblems.ciSystem : undefined}
                      data={(p.provider?.ciSystems ?? []).map((s) => ({ value: s, label: s }))}
                      value={bindDraft.ciSystem || null}
                      onChange={(v) => setBindDraft({ ...bindDraft, ciSystem: v ?? "" })}
                    />
                  </Grid.Col>
                  <Grid.Col span={{ base: 12, sm: 6 }}>
                    {p.workflows.length ? (
                      <Select
                        size="xs"
                        w="100%"
                        label="Pipeline or workflow"
                        required
                        searchable
                        error={bindShown ? bindProblems.pipelineRef : undefined}
                        data={p.workflows.map((w) => ({ value: w.path.split("/").pop() ?? w.path, label: `${w.name} (${w.path})` }))}
                        value={bindDraft.pipelineRef || null}
                        onChange={(v) => setBindDraft({ ...bindDraft, pipelineRef: v ?? "" })}
                      />
                    ) : (
                      <TextInput
                        size="xs"
                        w="100%"
                        label="Pipeline or workflow"
                        required
                        error={bindShown ? bindProblems.pipelineRef : undefined}
                        value={bindDraft.pipelineRef}
                        onChange={(e) => setBindDraft({ ...bindDraft, pipelineRef: e.currentTarget.value })}
                      />
                    )}
                  </Grid.Col>
                  <Grid.Col span={{ base: 12, sm: 2 }}>
                    <Button type="submit" size="xs" fullWidth>Bind</Button>
                  </Grid.Col>
                </Grid>
              </form>
            </Fieldset>

            {p.bindings.length > 0 && (
              <Table.ScrollContainer minWidth={480}>
                <Table striped>
                  <Table.Thead><Table.Tr><Table.Th>CI System</Table.Th><Table.Th>Pipeline</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr></Table.Thead>
                  <Table.Tbody>
                    {p.bindings.map((b) => (
                      <Table.Tr key={b.publicId}>
                        <Table.Td>{b.ciSystem}</Table.Td>
                        <Table.Td><Code>{b.pipelineRef}</Code></Table.Td>
                        <Table.Td>
                          <Group justify="end">
                            <Button
                              size="compact-xs"
                              variant={p.selectedBinding?.publicId === b.publicId ? "filled" : "default"}
                              onClick={() => p.onSelectBinding?.(b.publicId)}
                            >
                              Runs
                            </Button>
                          </Group>
                        </Table.Td>
                      </Table.Tr>
                    ))}
                  </Table.Tbody>
                </Table>
              </Table.ScrollContainer>
            )}

            {p.selectedBinding && (
              <Stack gap="xs">
                <Fieldset legend={`Trigger ${p.selectedBinding.pipelineRef}`}>
                  <form
                    noValidate
                    onSubmit={(e) => {
                      e.preventDefault();
                      setTrigShown(true);
                      if (!hasProblems(trigProblems)) p.onTriggerCi?.(trigDraft);
                    }}
                  >
                    <Grid gutter="xs" align="flex-end">
                      <Grid.Col span={{ base: 12, sm: 5 }}>
                        <Select
                          size="xs"
                          w="100%"
                          label="Branch"
                          required
                          searchable
                          error={trigShown ? trigProblems.ref : undefined}
                          data={branchOptions}
                          value={trigDraft.ref || null}
                          onChange={(v) => {
                            const nextRef = v ?? "";
                            const b = p.branches.find((x) => x.name === nextRef);
                            setTrigDraft({ ref: nextRef, commitSha: b?.headSha ?? b?.commitSha ?? trigDraft.commitSha });
                          }}
                        />
                      </Grid.Col>
                      <Grid.Col span={{ base: 12, sm: 5 }}>
                        <TextInput
                          size="xs"
                          w="100%"
                          label="Commit SHA"
                          required
                          error={trigShown ? trigProblems.commitSha : undefined}
                          value={trigDraft.commitSha}
                          onChange={(e) => setTrigDraft({ ...trigDraft, commitSha: e.currentTarget.value })}
                        />
                      </Grid.Col>
                      <Grid.Col span={{ base: 12, sm: 2 }}>
                        <Button type="submit" size="xs" fullWidth loading={p.busy}>Trigger</Button>
                      </Grid.Col>
                    </Grid>
                  </form>
                </Fieldset>
                {p.runs && p.runs.length > 0 && (
                  <Table.ScrollContainer minWidth={520}>
                    <Table striped>
                      <Table.Thead><Table.Tr><Table.Th>Ref</Table.Th><Table.Th>Commit</Table.Th><Table.Th>State</Table.Th><Table.Th>Timeline</Table.Th></Table.Tr></Table.Thead>
                      <Table.Tbody>
                        {p.runs.map((r) => (
                          <Table.Tr key={r.publicId}>
                            <Table.Td>{r.ref}</Table.Td>
                            <Table.Td><Code>{r.commitSha.slice(0, 8)}</Code></Table.Td>
                            <Table.Td>
                              <Group gap="xs" wrap="nowrap">
                                <StateBadge state={r.state} />
                                {!isTerminal(r) && <Badge size="xs" variant="dot" color="olive">Polling</Badge>}
                              </Group>
                            </Table.Td>
                            <Table.Td className="tabular-nums">
                              {runTimeline(r).map((st) => `${STATE_LABEL[st.state]} ${fmtDate(st.at)}`).join(" -> ")}
                            </Table.Td>
                          </Table.Tr>
                        ))}
                      </Table.Tbody>
                    </Table>
                  </Table.ScrollContainer>
                )}
              </Stack>
            )}
          </Stack>
        </Paper>
      )}
    </Stack>
  );
}
