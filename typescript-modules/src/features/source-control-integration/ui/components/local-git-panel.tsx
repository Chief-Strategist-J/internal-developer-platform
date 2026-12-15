"use client";

import React, { useState } from "react";
import {
  Alert, Badge, Box, Button, Checkbox, Code, Fieldset, Grid, Group, Paper, ScrollArea, Select,
  Skeleton, Stack, Table, Text, Textarea, TextInput
} from "@mantine/core";
import { IconAlertTriangle, IconGitBranch, IconLock, IconRefresh, IconTerminal2 } from "@tabler/icons-react";
import {
  LOCAL_GIT_OPS, LOCAL_JOB_STATES, LocalGitDraft, LocalGitJobDetail, LocalGitJobView, LocalGitOp,
  LocalGitStatus, Repository
} from "../../models/source-control-integration.model";
import {
  EMPTY_LOCAL_GIT_DRAFT, hasProblems, stripAnsiAndFormatLog, validateLocalGitDraft
} from "../../controller/source-control-integration.controller";
import { StateBadge } from "./state-badge";

const fmtDate = (v?: string): string => (v ? new Date(v).toLocaleString() : "—");

export interface LocalGitPanelProps {
  branches?: readonly string[];
  repo: Repository;
  status: LocalGitStatus | null;
  jobs: readonly LocalGitJobView[];
  selectedJob: LocalGitJobDetail | null;
  protectedBranches: readonly string[];
  busy: boolean;
  loadingStatus?: boolean;
  loadingJobs?: boolean;
  statusFilter?: string;
  hasMoreJobs?: boolean;
  onEnqueue: (draft: LocalGitDraft) => void;
  onInspectJob: (jobId: string) => void;
  onRefresh: () => void;
  onFilterJobs?: (status: string) => void;
  onLoadMoreJobs?: () => void;
}

export function LocalGitPanel(p: LocalGitPanelProps) {
  const [draft, setDraft] = useState<LocalGitDraft>(EMPTY_LOCAL_GIT_DRAFT);
  const [shown, setShown] = useState(false);
  const problems = validateLocalGitDraft(draft, p.protectedBranches);
  const err = (k: keyof LocalGitDraft) => (shown ? problems[k] : undefined);
  const branchNames = [...(p.branches ?? [])];

  const isProtectedWrite =
    (draft.operation === "commit" || draft.operation === "push") &&
    Boolean(draft.branch.trim()) &&
    p.protectedBranches.includes(draft.branch.trim());

  const activeJobRunning =
    p.selectedJob?.job.status === "QUEUED" || p.selectedJob?.job.status === "RUNNING";

  return (
    <Stack gap="md">
      <Paper withBorder p="sm" bg="var(--bg-surface-elevated)">
        <Group justify="space-between" mb="xs" wrap="wrap" gap="xs">
          <Group gap="xs">
            <IconGitBranch size={15} aria-hidden="true" />
            <Text fw={600} size="sm">Isolated workspace for {p.repo.owner}/{p.repo.name}</Text>
          </Group>
          <Button
            size="xs"
            variant="default"
            leftSection={<IconRefresh size={13} aria-hidden="true" />}
            loading={p.loadingStatus}
            onClick={p.onRefresh}
          >
            Refresh status
          </Button>
        </Group>

        {p.loadingStatus ? (
          <Skeleton height={52} />
        ) : p.status ? (
          <Stack gap="xs">
            <Group gap="xs" wrap="wrap">
              <Badge size="xs" variant="light">Workspace: {p.status.workspaceId}</Badge>
              <Badge size="xs" variant="outline">State: {p.status.state}</Badge>
              <Badge size="xs" variant="light" color="olive">Branch: {p.status.branch || "detached"}</Badge>
              <Badge size="xs" variant="outline" className="mono-id">HEAD: {p.status.headSha.slice(0, 12) || "none"}</Badge>
              <Badge size="xs" variant="light" color={p.status.clean ? "green" : "orange"}>
                {p.status.clean ? "Clean worktree" : "Dirty worktree"}
              </Badge>
            </Group>
            {(p.status.modified.length > 0 || p.status.untracked.length > 0 || p.status.staged.length > 0) && (
              <Group gap="xs" wrap="wrap">
                {p.status.staged.map((f) => <Badge key={`st-${f}`} size="xs" color="green" variant="dot">staged: {f}</Badge>)}
                {p.status.modified.map((f) => <Badge key={`mod-${f}`} size="xs" color="orange" variant="dot">modified: {f}</Badge>)}
                {p.status.untracked.map((f) => <Badge key={`un-${f}`} size="xs" color="gray" variant="dot">untracked: {f}</Badge>)}
              </Group>
            )}
          </Stack>
        ) : (
          <Group justify="space-between" wrap="wrap" gap="xs">
            <Text size="sm" c="dimmed">Workspace not cloned yet. Clone the repository into your isolated workspace.</Text>
            <Button
              size="xs"
              loading={p.busy}
              onClick={() => p.onEnqueue({ ...EMPTY_LOCAL_GIT_DRAFT, operation: "clone", branch: p.repo.defaultBranch ?? "main" })}
            >
              Clone repository
            </Button>
          </Group>
        )}
      </Paper>

      <Paper withBorder p="sm">
        <Fieldset legend="Enqueue local Git job">
          <form
            noValidate
            onSubmit={(e) => {
              e.preventDefault();
              setShown(true);
              if (!hasProblems(problems)) p.onEnqueue(draft);
            }}
          >
            <Stack gap="sm">
              <Grid gutter="sm" align="flex-start">
                <Grid.Col span={{ base: 12, sm: 4 }}>
                  <Select
                    size="xs"
                    w="100%"
                    label="Operation"
                    allowDeselect={false}
                    data={LOCAL_GIT_OPS.map((op) => ({ value: op, label: op }))}
                    value={draft.operation}
                    onChange={(v) => setDraft({ ...draft, operation: (v ?? "clone") as LocalGitOp })}
                  />
                </Grid.Col>
                {(draft.operation === "clone" || draft.operation === "checkout" || draft.operation === "pull" || draft.operation === "commit" || draft.operation === "push") && (
                  <Grid.Col span={{ base: 12, sm: 8 }}>
                    {draft.createBranch && draft.operation === "checkout" ? (
                      <TextInput
                        size="xs"
                        w="100%"
                        label="New branch name"
                        required
                        error={err("branch")}
                        value={draft.branch}
                        onChange={(e) => setDraft({ ...draft, branch: e.currentTarget.value })}
                      />
                    ) : (
                      <Select
                        size="xs"
                        w="100%"
                        label="Branch"
                        searchable
                        clearable
                        error={err("branch")}
                        data={branchNames}
                        value={draft.branch || null}
                        onChange={(v) => setDraft({ ...draft, branch: v ?? "" })}
                      />
                    )}
                  </Grid.Col>
                )}
              </Grid>

              {draft.operation === "checkout" && (
                <Checkbox
                  size="xs"
                  label="Create branch if missing"
                  checked={draft.createBranch}
                  onChange={(e) => setDraft({ ...draft, createBranch: e.currentTarget.checked })}
                />
              )}

              {draft.operation === "compare" && (
                <Grid gutter="sm" align="flex-start">
                  <Grid.Col span={{ base: 12, sm: 6 }}>
                    <Select
                      size="xs"
                      w="100%"
                      label="Base branch"
                      required
                      searchable
                      error={err("baseBranch")}
                      data={branchNames}
                      value={draft.baseBranch || null}
                      onChange={(v) => setDraft({ ...draft, baseBranch: v ?? "" })}
                    />
                  </Grid.Col>
                  <Grid.Col span={{ base: 12, sm: 6 }}>
                    <Select
                      size="xs"
                      w="100%"
                      label="Head branch"
                      required
                      searchable
                      error={err("headBranch")}
                      data={branchNames}
                      value={draft.headBranch || null}
                      onChange={(v) => setDraft({ ...draft, headBranch: v ?? "" })}
                    />
                  </Grid.Col>
                </Grid>
              )}

              {draft.operation === "commit" && (
                <Stack gap="sm">
                  <Grid gutter="sm" align="flex-start">
                    <Grid.Col span={{ base: 12, sm: 6 }}>
                      <TextInput
                        size="xs"
                        w="100%"
                        label="Relative file path"
                        required
                        placeholder="src/config.yaml"
                        error={err("filePath")}
                        value={draft.filePath}
                        onChange={(e) => setDraft({ ...draft, filePath: e.currentTarget.value })}
                      />
                    </Grid.Col>
                    <Grid.Col span={{ base: 12, sm: 6 }}>
                      <TextInput
                        size="xs"
                        w="100%"
                        label="Commit message"
                        required
                        placeholder="chore: update configuration"
                        error={err("message")}
                        value={draft.message}
                        onChange={(e) => setDraft({ ...draft, message: e.currentTarget.value })}
                      />
                    </Grid.Col>
                  </Grid>
                  <Textarea
                    size="xs"
                    w="100%"
                    label="File content"
                    minRows={3}
                    value={draft.fileContent}
                    onChange={(e) => setDraft({ ...draft, fileContent: e.currentTarget.value })}
                  />
                </Stack>
              )}

              {isProtectedWrite && (
                <Alert
                  role="alert"
                  color="red"
                  icon={<IconLock size={15} aria-hidden="true" />}
                >
                  Protected branch &ldquo;{draft.branch}&rdquo; cannot receive direct {draft.operation} operations. Switch to a feature branch first.
                </Alert>
              )}

              <Group justify="flex-end">
                <Button type="submit" size="xs" loading={p.busy} disabled={isProtectedWrite}>
                  Queue local Git job
                </Button>
              </Group>
            </Stack>
          </form>
        </Fieldset>
      </Paper>

      <Paper withBorder p="sm">
        <Group justify="space-between" align="center" mb="xs" wrap="wrap" gap="xs">
          <Text fw={600} size="sm">Execution jobs ({p.jobs.length})</Text>
          {p.onFilterJobs && (
            <Select
              size="xs"
              w={{ base: "100%", sm: 200 }}
              aria-label="Filter job status"
              placeholder="Filter job status"
              clearable
              data={[...LOCAL_JOB_STATES]}
              value={p.statusFilter || null}
              onChange={(v) => p.onFilterJobs?.(v ?? "")}
            />
          )}
        </Group>

        {p.loadingJobs && !p.jobs.length ? (
          <Stack gap="xs"><Skeleton height={34} /><Skeleton height={34} /></Stack>
        ) : (
          <Table.ScrollContainer minWidth={680}>
            <Table striped highlightOnHover>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Job ID</Table.Th>
                  <Table.Th>Operation</Table.Th>
                  <Table.Th>Status</Table.Th>
                  <Table.Th>Branch</Table.Th>
                  <Table.Th>Updated</Table.Th>
                  <Table.Th ta="right">Actions</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {p.jobs.map((j) => (
                  <Table.Tr key={j.jobId}>
                    <Table.Td><Code>{j.jobId}</Code></Table.Td>
                    <Table.Td>{j.operation}</Table.Td>
                    <Table.Td><StateBadge state={j.status} /></Table.Td>
                    <Table.Td>{j.result?.branch ?? j.params?.branch ?? "—"}</Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{fmtDate(j.updatedAt)}</Table.Td>
                    <Table.Td>
                      <Group justify="end">
                        <Button
                          size="compact-xs"
                          variant={p.selectedJob?.job.jobId === j.jobId ? "filled" : "default"}
                          onClick={() => p.onInspectJob(j.jobId)}
                        >
                          Logs
                        </Button>
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
        {!p.jobs.length && !p.loadingJobs && <Text size="sm" c="dimmed" mt="xs">No local Git jobs queued yet.</Text>}
        {p.hasMoreJobs && p.onLoadMoreJobs && (
          <Button size="xs" variant="default" mt="sm" loading={p.loadingJobs} onClick={p.onLoadMoreJobs}>
            Load more jobs
          </Button>
        )}
      </Paper>

      {p.selectedJob && (
        <Paper withBorder p="sm">
          <Group justify="space-between" mb="xs" wrap="wrap">
            <Group gap="xs">
              <IconTerminal2 size={15} aria-hidden="true" />
              <Text fw={600} size="sm">Job <Code>{p.selectedJob.job.jobId}</Code></Text>
              <StateBadge state={p.selectedJob.job.status} />
            </Group>
            {activeJobRunning && (
              <Badge size="xs" variant="dot" color="olive">Live 5s polling</Badge>
            )}
          </Group>

          {p.selectedJob.job.errorMessage && (
            <Alert role="alert" color="red" mb="xs" icon={<IconAlertTriangle size={14} aria-hidden="true" />}>
              {p.selectedJob.job.errorCode ? `${p.selectedJob.job.errorCode}: ` : ""}{p.selectedJob.job.errorMessage}
            </Alert>
          )}

          {p.selectedJob.job.result?.patch && (
            <Box mb="xs">
              <Text size="xs" fw={600} mb={4}>Compare unified patch</Text>
              <Code block>{p.selectedJob.job.result.patch}</Code>
            </Box>
          )}

          <ScrollArea
            h={220}
            type="auto"
            style={{
              border: "1px solid var(--border-subtle)",
              borderRadius: "var(--mantine-radius-sm)",
              background: "var(--bg-terminal)",
              color: "var(--fg-terminal)",
              padding: 8
            }}
          >
            <Box style={{ fontFamily: "var(--mantine-font-family-monospace)", fontSize: "0.75rem", whiteSpace: "pre-wrap", fontVariantNumeric: "tabular-nums" }}>
              {p.selectedJob.logs.map((l) => {
                const scrubbed = stripAnsiAndFormatLog(l.chunk);
                return (
                  <div key={l.logId}>
                    <span style={{ color: "var(--fg-terminal-muted)", marginRight: 8 }}>[{l.seq}] {l.stream}:</span>
                    <span>{scrubbed.map((s) => s.text).join("\n")}</span>
                  </div>
                );
              })}
              {!p.selectedJob.logs.length && (
                <Text size="xs" style={{ color: "var(--fg-terminal-muted)" }}>Waiting for execution logs...</Text>
              )}
            </Box>
          </ScrollArea>
        </Paper>
      )}
    </Stack>
  );
}
