"use client";

import { useEffect, useMemo, useState } from "react";
import {
  Alert, Badge, Box, Code, CopyButton, Fieldset, Grid, Group, Paper, ScrollArea,
  Skeleton, Stack, Table, Text, Timeline
} from "@mantine/core";
import {
  IconAlertTriangle, IconCheck, IconCopy, IconPackage, IconPlayerPause, IconPlayerPlay, IconPlus,
  IconRefresh, IconRocket, IconTrash, IconX
} from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../../shared/theme/theme";
import { AppActionIcon, AppButton } from "../../../../shared/ui/action-button";
import { AppSegmentedControl, AppSelect, AppSwitch, AppTextarea, AppTextInput } from "../../../../shared/ui/inputs";
import { SectionHeader } from "../../../../shared/ui/section-header";
import {
  formatArtifactBytes, hasProblems, isTerminal, isWorkflowRunActive, parseWorkflowInputsText,
  runTimeline, stripAnsiAndFormatLog, validateBinding, validateTrigger, validateWorkflowDispatch
} from "../../controller/source-control-integration.controller";
import {
  BindingDraft, Branch, CiBinding, CiRun, InFlightAction, Provider, Repository, STATE_LABEL, TriggerDraft,
  Workflow, WorkflowArtifact, WorkflowDispatchDraft, WorkflowJob, WorkflowLogsResult, WorkflowRunDetail,
  WorkflowRunFilters
} from "../../models/source-control-integration.model";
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
    <Stack gap={16} w="100%">
      {(activeRunCount > 0 || (p.inFlightActions && p.inFlightActions.length > 0)) && (
        <Alert
          role="status"
          color={THEME_STATUS_COLOR.active}
          variant="light"
          icon={<IconRocket size={15} aria-hidden="true" />}
        >
          <Group justify="space-between" wrap="wrap" gap={8}>
            <Stack gap={8}>
              <Text size="sm" fw={600}>
                {activeRunCount > 0
                  ? `${activeRunCount} workflow run(s) in progress — live 10s polling ${p.pollingPaused ? "paused" : "active"}.`
                  : "Tracking in-flight workflow operation outcomes."}
              </Text>
              {p.inFlightActions && p.inFlightActions.length > 0 && (
                <Group gap={8} wrap="wrap">
                  {p.inFlightActions.slice(0, 4).map((a) => (
                    <Badge
                      key={a.operationId}
                      size="xs"
                      variant="light"
                      color={a.status === "failed" ? "red" : a.status === "succeeded" ? "green" : "olive"}
                      className="tabular-nums"
                    >
                      {a.kind}: {a.status} ({a.operationId.slice(0, 8)})
                    </Badge>
                  ))}
                </Group>
              )}
            </Stack>
            {p.onTogglePolling && (
              <AppButton
                compact
                intent="secondary"
                leftSection={p.pollingPaused ? <IconPlayerPlay size={12} aria-hidden="true" /> : <IconPlayerPause size={12} aria-hidden="true" />}
                onClick={p.onTogglePolling}
              >
                {p.pollingPaused ? "Resume polling" : "Pause polling"}
              </AppButton>
            )}
          </Group>
        </Alert>
      )}

      <Paper withBorder w="100%" p={16} radius="lg" bg="var(--bg-surface)">
        <Stack gap={12}>
          <SectionHeader
            title="Dispatch GitHub workflow"
            icon={<IconRocket size={15} aria-hidden="true" />}
            actions={
              <AppSegmentedControl
                compact
                value={inputMode}
                onChange={(v) => setInputMode(v as "kv" | "raw")}
                data={[
                  { value: "kv", label: "Key-Value Builder" },
                  { value: "raw", label: "KEY=VALUE Text" }
                ]}
              />
            }
          />
          <form
            noValidate
            onSubmit={(e) => {
              e.preventDefault();
              setShown(true);
              if (!hasProblems(problems)) p.onDispatch(draft.workflowId, draft.ref, collectInputs());
            }}
          >
            <Stack gap={10} pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <Grid gutter={8} align="flex-start">
                <Grid.Col span={{ base: 12, sm: 6 }}>
                  <AppSelect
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
                  <AppSelect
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
                <Stack gap={8}>
                  {kvPairs.map((pair, idx) => (
                    <Grid key={pair.id} gutter={8} align="flex-end">
                      <Grid.Col span={{ base: 12, sm: 5 }}>
                        <AppTextInput
                          clearable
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
                        <AppTextInput
                          clearable
                          label={idx === 0 ? "Input value" : undefined}
                          aria-label={`Input value ${idx + 1}`}
                          value={pair.value}
                          onChange={(e) => {
                            const v = e.currentTarget.value;
                            setKvPairs((rows) => rows.map((r) => (r.id === pair.id ? { ...r, value: v } : r)));
                          }}
                        />
                      </Grid.Col>
                      <Grid.Col span={{ base: 2, sm: 2 }}>
                        <AppActionIcon
                          variant="subtle"
                          color="red"
                          aria-label={`Remove input row ${idx + 1}`}
                          disabled={kvPairs.length === 1}
                          onClick={() => setKvPairs((rows) => rows.filter((r) => r.id !== pair.id))}
                        >
                          <IconTrash size={14} aria-hidden="true" />
                        </AppActionIcon>
                      </Grid.Col>
                    </Grid>
                  ))}
                  <Group justify="space-between" gap={8}>
                    <AppButton
                      type="button"
                      compact
                      intent="secondary"
                      leftSection={<IconPlus size={12} aria-hidden="true" />}
                      onClick={() => setKvPairs((rows) => [...rows, { id: `kv-${rows.length + 1}-${Date.now()}`, key: "", value: "" }])}
                    >
                      Add input
                    </AppButton>
                    <AppButton type="submit" compact loading={p.busy}>Dispatch workflow</AppButton>
                  </Group>
                </Stack>
              ) : (
                <Stack gap={8}>
                  <AppTextarea
                    clearable
                    label="Dispatch inputs (KEY=VALUE per line)"
                    value={draft.inputsText}
                    onChange={(e) => setDraft({ ...draft, inputsText: e.currentTarget.value })}
                  />
                  <Group justify="flex-end" gap={8}>
                    <AppButton type="submit" compact loading={p.busy}>Dispatch workflow</AppButton>
                  </Group>
                </Stack>
              )}
            </Stack>
          </form>
        </Stack>
      </Paper>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Workflow runs"
            count={p.workflowRuns.length}
            icon={<IconRocket size={15} aria-hidden="true" />}
          />
          <Grid columns={24} gutter={8} align="flex-end" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
            <Grid.Col span={{ base: 24, sm: 12, md: 5 }}>
              <AppSelect
                searchable
                label="Workflow filter"
                clearable
                data={workflowOptions}
                value={filters.workflowId || null}
                onChange={(v) => setFilters({ ...filters, workflowId: v ?? "" })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 24, sm: 12, md: 5 }}>
              <AppSelect
                label="Branch filter"
                clearable
                searchable
                data={branchOptions}
                value={filters.branch || null}
                onChange={(v) => setFilters({ ...filters, branch: v ?? "" })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 8, md: 4 }}>
              <AppSelect
                searchable
                label="Status filter"
                clearable
                data={["queued", "in_progress", "completed", "waiting"]}
                value={filters.status || null}
                onChange={(v) => setFilters({ ...filters, status: v ?? "" })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 8, md: 4 }}>
              <AppTextInput
                clearable
                label="Event filter"
                value={filters.event}
                onChange={(e) => setFilters({ ...filters, event: e.currentTarget.value })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 8, md: 3 }}>
              <AppTextInput
                clearable
                label="Commit SHA"
                placeholder="sha"
                value={filters.sha}
                onChange={(e) => setFilters({ ...filters, sha: e.currentTarget.value })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 24, md: 3 }}>
              {p.onFilterRuns && (
                <AppButton
                  intent="secondary"
                  fullWidth
                  onClick={() => p.onFilterRuns?.(filters)}
                >
                  Filter runs
                </AppButton>
              )}
            </Grid.Col>
          </Grid>

          {p.loadingRuns && !p.workflowRuns.length ? (
            <Stack gap={8}><Skeleton height={34} /><Skeleton height={34} /></Stack>
          ) : (
            <Table.ScrollContainer minWidth={780}>
              <Table>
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
                      <Table.Td className="tabular-nums"><Code className="tabular-nums">{r.runId}</Code> <Text component="span" size="xs" c="var(--text-muted)">#{r.runNumber}</Text></Table.Td>
                      <Table.Td><Text size="sm" fw={500}>{r.name ?? r.workflowId}</Text></Table.Td>
                      <Table.Td className="tabular-nums"><Code className="tabular-nums">{r.headBranch ?? r.headSha.slice(0, 8)}</Code></Table.Td>
                      <Table.Td><Text size="xs" c="var(--text-secondary)">{r.event ?? "—"}</Text></Table.Td>
                      <Table.Td>
                        <Badge
                          size="xs"
                          variant="light"
                          color={r.conclusion === "success" ? "green" : r.conclusion === "failure" ? "red" : isWorkflowRunActive(r) ? "olive" : "gray"}
                        >
                          {r.status}{r.conclusion ? ` / ${r.conclusion}` : ""}
                        </Badge>
                      </Table.Td>
                      <Table.Td ta="right">
                        <Group gap={8} justify="flex-end" wrap="nowrap">
                          <AppButton compact intent={p.selectedRunId === r.runId ? "primary" : "secondary"} onClick={() => p.onSelectRun(r.runId)}>
                            Inspect
                          </AppButton>
                          <AppButton compact intent="secondary" loading={p.busy} onClick={() => p.onRerun(r.runId)}>
                            Rerun
                          </AppButton>
                          <AppButton compact intent="secondary" loading={p.busy} onClick={() => p.onRerunFailed(r.runId)}>
                            Rerun failed
                          </AppButton>
                          {isWorkflowRunActive(r) && (
                            <AppButton
                              compact
                              intent="danger"
                              loading={p.busy}
                              confirmTitle="Cancel workflow run"
                              confirmMessage={`Cancel active workflow run ${r.runId}?`}
                              confirmLabel="Cancel run"
                              cancelLabel="Keep running"
                              onClick={() => p.onCancel(r.runId)}
                            >
                              Cancel
                            </AppButton>
                          )}
                        </Group>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          )}
          {!p.workflowRuns.length && !p.loadingRuns && <Text size="sm" c="dimmed">No workflow runs discovered for this repository.</Text>}
          {p.hasMoreRuns && p.onLoadMoreRuns && (
            <AppButton compact intent="secondary" loading={p.loadingRuns} onClick={p.onLoadMoreRuns}>
              Load more runs
            </AppButton>
          )}
        </Stack>
      </Paper>

      {p.selectedRunId && (
        <Paper withBorder w="100%" p={16}>
          <Stack gap={16}>
            <SectionHeader
              title={`Workflow run ${p.selectedRunId}${activeRunInView ? ` — ${activeRunInView.name ?? activeRunInView.workflowId}` : ""}`}
              subtitle={
                activeRunInView
                  ? `Status: ${activeRunInView.status} ${activeRunInView.conclusion ? `(${activeRunInView.conclusion})` : ""} · Attempt #${activeRunInView.runAttempt}`
                  : undefined
              }
              icon={<IconRocket size={15} aria-hidden="true" />}
              actions={
                <AppButton compact intent="secondary" leftSection={<IconRefresh size={12} aria-hidden="true" />} onClick={() => p.onSelectRun(p.selectedRunId)}>
                  Refresh run
                </AppButton>
              }
            />

            {p.loadingDetail ? (
              <Stack gap={8}><Skeleton height={80} /><Skeleton height={140} /></Stack>
            ) : (
              <Grid gutter={16} align="flex-start">
                <Grid.Col span={{ base: 12, lg: 5 }}>
                  <Stack gap={16}>
                    <Text size="sm" fw={600} className="tabular-nums">Jobs &amp; Steps ({p.runJobs.length})</Text>
                    <Timeline bulletSize={18} lineWidth={2}>
                      {p.runJobs.map((j) => {
                        const jobSelected = p.selectedJobId === j.jobId;
                        return (
                          <Timeline.Item
                            key={j.jobId}
                            color={j.conclusion === "success" ? "green" : j.conclusion === "failure" ? "red" : "olive"}
                            bullet={j.conclusion === "failure" ? <IconX size={10} aria-hidden="true" /> : <IconCheck size={10} aria-hidden="true" />}
                            title={
                              <Group justify="space-between" gap={8} wrap="nowrap">
                                <AppButton
                                  compact
                                  miw={0}
                                  intent={jobSelected ? "primary" : "ghost"}
                                  onClick={() => p.onSelectJob?.(p.selectedRunId, j.jobId)}
                                >
                                  <Text size="xs" className="tabular-nums" truncate>{j.name} [{j.jobId}]</Text>
                                </AppButton>
                                <Badge size="xs" variant="outline" style={{ flexShrink: 0 }}>{j.conclusion ?? j.status}</Badge>
                              </Group>
                            }
                          >
                            <Stack gap={8} mt={8}>
                              {j.steps.map((st) => (
                                <Text key={`${j.jobId}-${st.number}`} size="xs" c="dimmed" className="tabular-nums">
                                  #{st.number} {st.name} — {st.status}{st.conclusion ? ` (${st.conclusion})` : ""}
                                </Text>
                              ))}
                            </Stack>
                          </Timeline.Item>
                        );
                      })}
                    </Timeline>

                    <Box>
                      <Group gap={8} mb={8}>
                        <IconPackage size={14} aria-hidden="true" />
                        <Text size="sm" fw={600} className="tabular-nums">Artifacts metadata ({p.runArtifacts.length})</Text>
                      </Group>
                      {p.runArtifacts.length > 0 ? (
                        <Table.ScrollContainer minWidth={380}>
                          <Table>
                            <Table.Thead>
                              <Table.Tr><Table.Th>Artifact ID</Table.Th><Table.Th>Name</Table.Th><Table.Th ta="right">Size</Table.Th><Table.Th>Expired</Table.Th></Table.Tr>
                            </Table.Thead>
                            <Table.Tbody>
                              {p.runArtifacts.map((a) => (
                                <Table.Tr key={a.artifactId}>
                                  <Table.Td><Code className="tabular-nums">{a.artifactId}</Code></Table.Td>
                                  <Table.Td>{a.name}</Table.Td>
                                  <Table.Td ta="right" className="tabular-nums">{formatArtifactBytes(a.sizeInBytes)}</Table.Td>
                                  <Table.Td>{a.expired ? "Yes" : "No"}</Table.Td>
                                </Table.Tr>
                              ))}
                            </Table.Tbody>
                          </Table>
                        </Table.ScrollContainer>
                      ) : (
                        <Text size="sm" c="dimmed">No artifacts recorded.</Text>
                      )}
                    </Box>
                  </Stack>
                </Grid.Col>

                <Grid.Col span={{ base: 12, lg: 7 }}>
                  <Stack gap={8}>
                    <Grid gutter={8} align="flex-start">
                      <Grid.Col span={{ base: 12, sm: 5 }}>
                        <AppSelect
                          searchable
                          label="Job logs scope"
                          clearable
                          placeholder="All jobs"
                          data={p.runJobs.map((j) => ({ value: j.jobId, label: `${j.name} (${j.jobId})` }))}
                          value={p.selectedJobId || null}
                          onChange={(v) => p.onSelectJob?.(p.selectedRunId, v ?? "")}
                        />
                      </Grid.Col>
                      <Grid.Col span={{ base: 12, sm: 7 }}>
                        <AppTextInput
                          isSearch
                          clearable
                          label="Search scrubbed logs"
                          placeholder="Filter lines..."
                          rightAction={logSearch.trim() ? <Badge size="xs" variant="light" className="tabular-nums">{logMatchesCount}</Badge> : undefined}
                          value={logSearch}
                          onChange={(e) => setLogSearch(e.currentTarget.value)}
                        />
                      </Grid.Col>
                    </Grid>
                    <Group justify="space-between" gap={8}>
                      <AppSwitch
                        compact
                        label="Wrap log lines"
                        checked={wrapLogs}
                        onChange={(e) => setWrapLogs(e.currentTarget.checked)}
                      />
                      {combinedLogText && (
                        <CopyButton value={combinedLogText}>
                          {({ copied, copy }) => (
                            <AppButton
                              compact
                              intent="secondary"
                              leftSection={copied ? <IconCheck size={12} aria-hidden="true" /> : <IconCopy size={12} aria-hidden="true" />}
                              onClick={copy}
                            >
                              {copied ? "Copied logs" : "Copy logs"}
                            </AppButton>
                          )}
                        </CopyButton>
                      )}
                    </Group>
                    {p.runLogs?.truncated && (
                      <Alert
                        role="alert"
                        color={THEME_STATUS_COLOR.warn}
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
                          <Box
                            key={entry.name}
                            style={{
                              border: "1px solid var(--border-subtle)",
                              borderRadius: "var(--mantine-radius-md)",
                              overflow: "hidden",
                              background: "var(--bg-terminal)"
                            }}
                          >
                            <Group
                              justify="space-between"
                              wrap="nowrap"
                              px={12}
                              py={6}
                              bg="var(--bg-terminal)"
                              style={{ borderBottom: "1px solid rgba(255, 255, 255, 0.08)" }}
                            >
                              <Group gap={8} wrap="nowrap" miw={0}>
                                <Group gap={4} wrap="nowrap" aria-hidden="true">
                                  <Box w={7} h={7} style={{ borderRadius: "999px", background: "rgba(255, 255, 255, 0.22)" }} />
                                  <Box w={7} h={7} style={{ borderRadius: "999px", background: "rgba(255, 255, 255, 0.14)" }} />
                                  <Box w={7} h={7} style={{ borderRadius: "999px", background: "rgba(255, 255, 255, 0.09)" }} />
                                </Group>
                                <Text
                                  size="xs"
                                  fw={500}
                                  ff="var(--mantine-font-family-monospace)"
                                  c="var(--fg-terminal)"
                                  truncate
                                >
                                  {entry.name}
                                </Text>
                              </Group>
                              <Text
                                fz={11}
                                ff="var(--mantine-font-family-monospace)"
                                c="var(--fg-terminal-muted)"
                                className="tabular-nums"
                                style={{ flexShrink: 0 }}
                              >
                                {filteredLines.length} lines
                              </Text>
                            </Group>
                            <ScrollArea
                              h={240}
                              type="auto"
                              style={{
                                background: "var(--bg-terminal)",
                                color: "var(--fg-terminal)",
                                padding: UI_SPACE.lg
                              }}
                            >
                              <Box style={{ fontFamily: "var(--mantine-font-family-monospace)", fontSize: "var(--mantine-font-size-xs)", whiteSpace: wrapLogs ? "pre-wrap" : "pre", fontVariantNumeric: "tabular-nums" }}>
                                {filteredLines.map((l) => (
                                  <div key={`${entry.name}-${l.lineNumber}`}>
                                    <span style={{ color: "var(--fg-terminal-muted)", marginRight: 8 }}>{String(l.lineNumber).padStart(4, " ")}</span>
                                    {l.hasRedaction ? <Badge size="xs" color="orange" variant="filled" mr={8}>REDACTED</Badge> : null}
                                    <span>{l.text}</span>
                                  </div>
                                ))}
                              </Box>
                            </ScrollArea>
                          </Box>
                        );
                      })
                    ) : (
                      <Text size="sm" c="dimmed">Select a run or job to stream scrubbed logs.</Text>
                    )}
                  </Stack>
                </Grid.Col>
              </Grid>
            )}
          </Stack>
        </Paper>
      )}

      {p.repo && p.bindings && p.onBindCi && p.onSelectBinding && p.onTriggerCi && (
        <Paper withBorder w="100%" p={16}>
          <Stack gap={16}>
            <SectionHeader
              title={`External CI bindings for ${p.repo.owner}/${p.repo.name}`}
              count={p.bindings.length}
              icon={<IconRocket size={15} aria-hidden="true" />}
            />
            <Fieldset legend="Bind external CI pipeline">
              <form
                noValidate
                onSubmit={(e) => {
                  e.preventDefault();
                  setBindShown(true);
                  if (!hasProblems(bindProblems)) p.onBindCi?.(bindDraft);
                }}
              >
                <Grid gutter={8} align="flex-end">
                  <Grid.Col span={{ base: 12, sm: 4 }}>
                    <AppSelect
                      searchable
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
                      <AppSelect
                        label="Pipeline or workflow"
                        required
                        searchable
                        error={bindShown ? bindProblems.pipelineRef : undefined}
                        data={p.workflows.map((w) => ({ value: w.path.split("/").pop() ?? w.path, label: `${w.name} (${w.path})` }))}
                        value={bindDraft.pipelineRef || null}
                        onChange={(v) => setBindDraft({ ...bindDraft, pipelineRef: v ?? "" })}
                      />
                    ) : (
                      <AppTextInput
                        clearable
                        label="Pipeline or workflow"
                        required
                        error={bindShown ? bindProblems.pipelineRef : undefined}
                        value={bindDraft.pipelineRef}
                        onChange={(e) => setBindDraft({ ...bindDraft, pipelineRef: e.currentTarget.value })}
                      />
                    )}
                  </Grid.Col>
                  <Grid.Col span={{ base: 12, sm: 2 }}>
                    <AppButton type="submit" fullWidth>Bind</AppButton>
                  </Grid.Col>
                </Grid>
              </form>
            </Fieldset>

            {p.bindings.length > 0 && (
              <Table.ScrollContainer minWidth={480}>
                <Table>
                  <Table.Thead><Table.Tr><Table.Th>CI System</Table.Th><Table.Th>Pipeline</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr></Table.Thead>
                  <Table.Tbody>
                    {p.bindings.map((b) => (
                      <Table.Tr key={b.publicId}>
                        <Table.Td>{b.ciSystem}</Table.Td>
                        <Table.Td><Code>{b.pipelineRef}</Code></Table.Td>
                        <Table.Td ta="right">
                          <Group justify="flex-end">
                            <AppButton
                              compact
                              intent={p.selectedBinding?.publicId === b.publicId ? "primary" : "secondary"}
                              onClick={() => p.onSelectBinding?.(b.publicId)}
                            >
                              Runs
                            </AppButton>
                          </Group>
                        </Table.Td>
                      </Table.Tr>
                    ))}
                  </Table.Tbody>
                </Table>
              </Table.ScrollContainer>
            )}

            {p.selectedBinding && (
              <Stack gap={8}>
                <Fieldset legend={`Trigger ${p.selectedBinding.pipelineRef}`}>
                  <form
                    noValidate
                    onSubmit={(e) => {
                      e.preventDefault();
                      setTrigShown(true);
                      if (!hasProblems(trigProblems)) p.onTriggerCi?.(trigDraft);
                    }}
                  >
                    <Grid gutter={8} align="flex-end">
                      <Grid.Col span={{ base: 12, sm: 5 }}>
                        <AppSelect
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
                        <AppTextInput
                          clearable
                          label="Commit SHA"
                          required
                          error={trigShown ? trigProblems.commitSha : undefined}
                          value={trigDraft.commitSha}
                          onChange={(e) => setTrigDraft({ ...trigDraft, commitSha: e.currentTarget.value })}
                        />
                      </Grid.Col>
                      <Grid.Col span={{ base: 12, sm: 2 }}>
                        <AppButton type="submit" fullWidth loading={p.busy}>Trigger</AppButton>
                      </Grid.Col>
                    </Grid>
                  </form>
                </Fieldset>
                {p.runs && p.runs.length > 0 && (
                  <Table.ScrollContainer minWidth={520}>
                    <Table>
                      <Table.Thead><Table.Tr><Table.Th>Git Reference</Table.Th><Table.Th>Commit</Table.Th><Table.Th>State</Table.Th><Table.Th>Timeline</Table.Th></Table.Tr></Table.Thead>
                      <Table.Tbody>
                        {p.runs.map((r) => (
                          <Table.Tr key={r.publicId}>
                            <Table.Td>{r.ref}</Table.Td>
                            <Table.Td><Code className="tabular-nums">{r.commitSha.slice(0, 8)}</Code></Table.Td>
                            <Table.Td>
                              <Group gap={8} wrap="nowrap">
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
