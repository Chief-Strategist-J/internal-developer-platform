"use client";

import { useState } from "react";
import {
  Alert, Badge, Box, Code, Fieldset, Grid, Group, Paper, ScrollArea, Skeleton, Stack, Table, Text
} from "@mantine/core";
import { IconGitBranch, IconLock, IconRefresh, IconTerminal2 } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../../shared/theme/theme";
import { AppButton } from "../../../../shared/ui/action-button";
import { AppCheckbox, AppSelect, AppTextarea, AppTextInput } from "../../../../shared/ui/inputs";
import { ProblemAlert } from "../../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../../shared/ui/section-header";
import {
  EMPTY_LOCAL_GIT_DRAFT, hasProblems, stripAnsiAndFormatLog, validateLocalGitDraft
} from "../../controller/source-control-integration.controller";
import {
  LOCAL_GIT_OPS, LOCAL_JOB_STATES, LocalGitDraft, LocalGitJobDetail, LocalGitJobView, LocalGitOp,
  LocalGitStatus, Repository
} from "../../models/source-control-integration.model";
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
    <Stack gap={16} w="100%">
      <Paper withBorder w="100%" p={16} bg="var(--bg-surface-elevated)">
        <Stack gap={16}>
          <SectionHeader
            title={`Isolated workspace for ${p.repo.owner}/${p.repo.name}`}
            icon={<IconGitBranch size={15} aria-hidden="true" />}
            actions={
              <AppButton
                compact
                intent="secondary"
                leftSection={<IconRefresh size={13} aria-hidden="true" />}
                loading={p.loadingStatus}
                onClick={p.onRefresh}
              >
                Refresh status
              </AppButton>
            }
          />

          {p.loadingStatus ? (
            <Skeleton height={52} />
          ) : p.status ? (
            <Stack gap={8}>
              <Group gap={8} wrap="wrap">
                <Badge size="xs" variant="light" className="tabular-nums">Workspace: {p.status.workspaceId}</Badge>
                <Badge size="xs" variant="outline">State: {p.status.state}</Badge>
                <Badge size="xs" variant="light" color="olive">Branch: {p.status.branch || "detached"}</Badge>
                <Badge size="xs" variant="outline" className="mono-id tabular-nums">HEAD: {p.status.headSha.slice(0, 12) || "none"}</Badge>
                <Badge size="xs" variant="light" color={p.status.clean ? "green" : "orange"}>
                  {p.status.clean ? "Clean worktree" : "Dirty worktree"}
                </Badge>
              </Group>
              {((p.status.modified ?? []).length > 0 || (p.status.untracked ?? []).length > 0 || (p.status.staged ?? []).length > 0) && (
                <Group gap={8} wrap="wrap">
                  {(p.status.staged ?? []).map((f) => <Badge key={`st-${f}`} size="xs" color="green" variant="dot">staged: {f}</Badge>)}
                  {(p.status.modified ?? []).map((f) => <Badge key={`mod-${f}`} size="xs" color="orange" variant="dot">modified: {f}</Badge>)}
                  {(p.status.untracked ?? []).map((f) => <Badge key={`un-${f}`} size="xs" color="gray" variant="dot">untracked: {f}</Badge>)}
                </Group>
              )}
            </Stack>
          ) : (
            <Group justify="space-between" wrap="wrap" gap={8}>
              <Text size="sm" c="dimmed">Workspace not cloned yet. Clone the repository into your isolated workspace.</Text>
              <AppButton
                compact
                loading={p.busy}
                onClick={() => p.onEnqueue({ ...EMPTY_LOCAL_GIT_DRAFT, operation: "clone", branch: p.repo.defaultBranch ?? "main" })}
              >
                Clone repository
              </AppButton>
            </Group>
          )}
        </Stack>
      </Paper>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Enqueue local Git job"
            icon={<IconTerminal2 size={15} aria-hidden="true" />}
          />
          <Fieldset legend="Job parameters">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                setShown(true);
                if (!hasProblems(problems)) p.onEnqueue(draft);
              }}
            >
              <Stack gap={8}>
                <Grid gap={8} align="flex-start">
                  <Grid.Col span={{ base: 12, sm: 4 }}>
                    <AppSelect
                      searchable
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
                        <AppTextInput
                          clearable
                          label="New branch name"
                          required
                          error={err("branch")}
                          value={draft.branch}
                          onChange={(e) => setDraft({ ...draft, branch: e.currentTarget.value })}
                        />
                      ) : (
                        <AppSelect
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
                  <AppCheckbox
                    label="Create branch if missing"
                    checked={draft.createBranch}
                    onChange={(e) => setDraft({ ...draft, createBranch: e.currentTarget.checked })}
                  />
                )}

                {draft.operation === "compare" && (
                  <Grid gap={8} align="flex-start">
                    <Grid.Col span={{ base: 12, sm: 6 }}>
                      <AppSelect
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
                      <AppSelect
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
                  <Stack gap={8}>
                    <Grid gap={8} align="flex-start">
                      <Grid.Col span={{ base: 12, sm: 6 }}>
                        <AppTextInput
                          clearable
                          label="Relative file path"
                          required
                          error={err("filePath")}
                          value={draft.filePath}
                          onChange={(e) => setDraft({ ...draft, filePath: e.currentTarget.value })}
                        />
                      </Grid.Col>
                      <Grid.Col span={{ base: 12, sm: 6 }}>
                        <AppTextInput
                          clearable
                          label="Commit message"
                          required
                          error={err("message")}
                          value={draft.message}
                          onChange={(e) => setDraft({ ...draft, message: e.currentTarget.value })}
                        />
                      </Grid.Col>
                    </Grid>
                    <AppTextarea
                      clearable
                      showCount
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
                    color={THEME_STATUS_COLOR.danger}
                    icon={<IconLock size={15} aria-hidden="true" />}
                  >
                    Protected branch &ldquo;{draft.branch}&rdquo; cannot receive direct {draft.operation} operations. Switch to a feature branch first.
                  </Alert>
                )}

                <Group justify="flex-end" gap={8}>
                  <AppButton type="submit" loading={p.busy} disabled={isProtectedWrite}>
                    Queue local Git job
                  </AppButton>
                </Group>
              </Stack>
            </form>
          </Fieldset>
        </Stack>
      </Paper>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Execution jobs"
            count={p.jobs.length}
            icon={<IconTerminal2 size={15} aria-hidden="true" />}
            actions={
              p.onFilterJobs ? (
                <AppSelect
                  searchable
                  w={{ base: "100%", sm: 320 }}
                  aria-label="Filter job status"
                  placeholder="Filter job status"
                  clearable
                  data={[...LOCAL_JOB_STATES]}
                  value={p.statusFilter || null}
                  onChange={(v) => p.onFilterJobs?.(v ?? "")}
                />
              ) : undefined
            }
          />

          {p.loadingJobs && !p.jobs.length ? (
            <Stack gap={8}><Skeleton height={34} /><Skeleton height={34} /></Stack>
          ) : (
            <Table.ScrollContainer minWidth={680}>
              <Table>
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
                      <Table.Td><Code className="tabular-nums">{j.jobId}</Code></Table.Td>
                      <Table.Td>{j.operation}</Table.Td>
                      <Table.Td><StateBadge state={j.status} /></Table.Td>
                      <Table.Td>{j.result?.branch ?? j.params?.branch ?? "—"}</Table.Td>
                      <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{fmtDate(j.updatedAt)}</Table.Td>
                      <Table.Td ta="right">
                        <Group justify="flex-end">
                          <AppButton
                            compact
                            intent={p.selectedJob?.job.jobId === j.jobId ? "primary" : "secondary"}
                            onClick={() => p.onInspectJob(j.jobId)}
                          >
                            Logs
                          </AppButton>
                        </Group>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          )}
          {!p.jobs.length && !p.loadingJobs && <Text size="sm" c="dimmed">No local Git jobs queued yet.</Text>}
          {p.hasMoreJobs && p.onLoadMoreJobs && (
            <AppButton compact intent="secondary" loading={p.loadingJobs} onClick={p.onLoadMoreJobs}>
              Load more jobs
            </AppButton>
          )}
        </Stack>
      </Paper>

      {p.selectedJob && (
        <Paper withBorder w="100%" p={16}>
          <Stack gap={16}>
            <SectionHeader
              title={`Job ${p.selectedJob.job.jobId}`}
              icon={<IconTerminal2 size={15} aria-hidden="true" />}
              badge={<StateBadge state={p.selectedJob.job.status} />}
              actions={activeJobRunning ? <Badge size="xs" variant="dot" color="olive">Live 5s polling</Badge> : undefined}
            />

            {p.selectedJob.job.errorMessage && (
              <ProblemAlert
                problem={{
                  detail: p.selectedJob.job.errorMessage,
                  ...(p.selectedJob.job.errorCode ? { code: p.selectedJob.job.errorCode } : {})
                }}
              />
            )}

            {p.selectedJob.job.result?.patch && (
              <Box>
                <Text size="sm" fw={600} mb={UI_SPACE.sm}>Compare unified patch</Text>
                <Code block>{p.selectedJob.job.result.patch}</Code>
              </Box>
            )}

            <ScrollArea
              h={220}
              type="auto"
              style={{
                border: "1px solid var(--border-subtle)",
                borderRadius: "var(--mantine-radius-md)",
                background: "var(--bg-terminal)",
                color: "var(--fg-terminal)",
                padding: UI_SPACE.lg
              }}
            >
              <Box style={{ fontFamily: "var(--mantine-font-family-monospace)", fontSize: "var(--mantine-font-size-xs)", whiteSpace: "pre-wrap", fontVariantNumeric: "tabular-nums" }}>
                {(p.selectedJob.logs ?? []).map((l) => {
                  const scrubbed = stripAnsiAndFormatLog(l.chunk);
                  return (
                    <div key={l.logId}>
                      <span style={{ color: "var(--fg-terminal-muted)", marginRight: 8 }}>[{l.seq}] {l.stream}:</span>
                      <span>{scrubbed.map((s) => s.text).join("\n")}</span>
                    </div>
                  );
                })}
                {!(p.selectedJob.logs ?? []).length && (
                  <Text size="sm" style={{ color: "var(--fg-terminal-muted)" }}>Waiting for execution logs...</Text>
                )}
              </Box>
            </ScrollArea>
          </Stack>
        </Paper>
      )}
    </Stack>
  );
}
