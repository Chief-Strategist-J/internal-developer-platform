"use client";

import React, { useMemo, useState } from "react";
import {
  Badge, Box, Code, CopyButton, Grid, Group, Paper, Skeleton, Stack, Table, Text
} from "@mantine/core";
import {
  IconCheck, IconCopy, IconFileDiff, IconGitBranch, IconGitCommit, IconGitPullRequest, IconLock,
  IconPlayerPlay, IconShieldCheck
} from "@tabler/icons-react";
import { UI_SPACE } from "../../../../shared/theme/theme";
import { AppButton } from "../../../../shared/ui/action-button";
import { AppSegmentedControl, AppSelect, AppSwitch, AppTextInput } from "../../../../shared/ui/inputs";
import { SectionHeader } from "../../../../shared/ui/section-header";
import { NoticeAlert } from "../../../../shared/ui/problem-alert";
import {
  commitAuthorOf, commitDateOf, hasProblems, parseUnifiedDiff, validateCompare
} from "../../controller/source-control-integration.controller";
import {
  Branch, BranchProtection, Commit, CommitDetail, CommitDiff, CommitFile, CommitFilters, CommitPullRequest,
  CompareResult, ParsedDiffFile, Repository, WorkflowRunDetail
} from "../../models/source-control-integration.model";

const fmtDate = (v?: string): string => (v ? new Date(v).toLocaleString() : "—");

export interface CommitInspectorPanelProps {
  repo: Repository;
  branches: readonly Branch[];
  branch: string;
  protection: BranchProtection | null;
  commits: readonly Commit[];
  hasMore: boolean;
  compareResult: CompareResult | null;
  selectedSha: string;
  commitDetail: CommitDetail | null;
  commitFiles: readonly CommitFile[];
  commitDiff: CommitDiff | null;
  commitPrs: readonly CommitPullRequest[];
  commitWorkflows: readonly WorkflowRunDetail[];
  commitFilters?: CommitFilters;
  loadingCommits?: boolean;
  loadingDetail?: boolean;
  onBranch: (b: string) => void;
  onMore: () => void;
  onCompare: (base: string, head: string) => void;
  onInspectCommit: (sha: string) => void;
  onBuild: (c: Commit) => void;
  onFilterCommits?: (filters: CommitFilters) => void;
  onOpenRun?: (runId: string) => void;
}

function DiffLinesTable({ file, mode, wrap }: { file: ParsedDiffFile; mode: "unified" | "split"; wrap: boolean }) {
  const monoStyle: React.CSSProperties = {
    fontFamily: "var(--mantine-font-family-monospace)",
    fontSize: "var(--mantine-font-size-xs)",
    whiteSpace: wrap ? "pre-wrap" : "pre",
    wordBreak: wrap ? "break-word" : "normal",
    fontVariantNumeric: "tabular-nums"
  };

  if (mode === "split") {
    return (
      <Table.ScrollContainer minWidth={640}>
        <Table withTableBorder withColumnBorders style={monoStyle}>
          <Table.Thead>
            <Table.Tr>
              <Table.Th w={48}>Old</Table.Th>
              <Table.Th w="46%">Base</Table.Th>
              <Table.Th w={48}>New</Table.Th>
              <Table.Th w="46%">Head</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {file.lines.map((line, idx) => {
              const leftText = line.kind === "add" ? "" : line.text;
              const rightText = line.kind === "del" ? "" : line.text;
              const leftBg = line.kind === "del" ? "var(--bg-diff-del)" : line.kind === "hunk" ? "var(--bg-surface-elevated)" : undefined;
              const rightBg = line.kind === "add" ? "var(--bg-diff-add)" : line.kind === "hunk" ? "var(--bg-surface-elevated)" : undefined;
              return (
                <Table.Tr key={`${file.path}-${idx}`}>
                  <Table.Td ta="right" className="tabular-nums" style={{ color: "var(--text-secondary)", background: leftBg, userSelect: "none" }}>{line.oldLine ?? ""}</Table.Td>
                  <Table.Td style={{ background: leftBg }}>{leftText}</Table.Td>
                  <Table.Td ta="right" className="tabular-nums" style={{ color: "var(--text-secondary)", background: rightBg, userSelect: "none" }}>{line.newLine ?? ""}</Table.Td>
                  <Table.Td style={{ background: rightBg }}>{rightText}</Table.Td>
                </Table.Tr>
              );
            })}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    );
  }

  return (
    <Table.ScrollContainer minWidth={640}>
      <Table withTableBorder style={monoStyle}>
        <Table.Tbody>
          {file.lines.map((line, idx) => {
            const bg =
              line.kind === "add"
                ? "var(--bg-diff-add)"
                : line.kind === "del"
                  ? "var(--bg-diff-del)"
                  : line.kind === "hunk"
                    ? "var(--bg-surface-elevated)"
                    : undefined;
            return (
              <Table.Tr key={`${file.path}-${idx}`} style={{ background: bg }}>
                <Table.Td w={48} ta="right" className="tabular-nums" style={{ color: "var(--text-secondary)", userSelect: "none" }}>{line.oldLine ?? ""}</Table.Td>
                <Table.Td w={48} ta="right" className="tabular-nums" style={{ color: "var(--text-secondary)", userSelect: "none" }}>{line.newLine ?? ""}</Table.Td>
                <Table.Td>{line.text}</Table.Td>
              </Table.Tr>
            );
          })}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

export function CommitInspectorPanel(p: CommitInspectorPanelProps) {
  const [filters, setFilters] = useState<CommitFilters>(
    p.commitFilters ?? { author: "", path: "", since: "", until: "" }
  );
  const [diffMode, setDiffMode] = useState<"unified" | "split">("unified");
  const [wrapLines, setWrapLines] = useState(true);
  const [activeFile, setActiveFile] = useState("");
  const [baseRef, setBaseRef] = useState("");
  const [headRef, setHeadRef] = useState("");
  const [cmpShown, setCmpShown] = useState(false);

  const cmpProblems = validateCompare(baseRef, headRef);
  const branchOptions = p.branches.map((b) => ({
    value: b.name,
    label: `${b.name}${b.isDefault ? " (default)" : ""}${b.protected ? " (protected)" : ""}`
  }));

  const parsedDiffFiles = useMemo(
    () => (p.commitDiff?.diff ? parseUnifiedDiff(p.commitDiff.diff) : []),
    [p.commitDiff?.diff]
  );

  const isDiffTruncated = Boolean(
    p.commitDiff?.diff && (p.commitDiff.diff.includes("[TRUNCATED") || p.commitDiff.diff.length >= 262144)
  );

  const visibleDiffFiles = activeFile
    ? parsedDiffFiles.filter((f) => f.path === activeFile || f.oldPath === activeFile)
    : parsedDiffFiles;

  const selectedCommit = p.commits.find((c) => c.sha === p.selectedSha);

  return (
    <Stack gap={16} w="100%">
      <Paper withBorder w="100%" p={16} bg="var(--bg-surface-elevated)">
        <Stack gap={16}>
          <SectionHeader
            title={`${p.repo.owner}/${p.repo.name}`}
            icon={<IconGitBranch size={15} aria-hidden="true" />}
            badge={
              p.protection ? (
                <Badge
                  size="xs"
                  variant="light"
                  color={p.protection.enforceAdmins ? "olive" : "gray"}
                  leftSection={<IconShieldCheck size={11} aria-hidden="true" />}
                >
                  {p.protection.requiredApprovals} approvals | force push {p.protection.allowForcePushes ? "allowed" : "blocked"}
                </Badge>
              ) : undefined
            }
            actions={
              p.onFilterCommits ? (
                <Group gap={8}>
                  <AppButton
                    compact
                    intent="secondary"
                    onClick={() => {
                      const clean: CommitFilters = { author: "", path: "", since: "", until: "" };
                      setFilters(clean);
                      p.onFilterCommits?.(clean);
                    }}
                  >
                    Clear filters
                  </AppButton>
                  <AppButton compact onClick={() => p.onFilterCommits?.(filters)}>
                    Apply filters
                  </AppButton>
                </Group>
              ) : undefined
            }
          />
          <Grid columns={24} gutter={8} align="flex-end">
            <Grid.Col span={{ base: 24, sm: 12, md: 6 }}>
              <AppSelect
                label="Branch"
                allowDeselect={false}
                searchable
                data={branchOptions}
                value={p.branch || null}
                onChange={(v) => p.onBranch(v ?? "")}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 24, sm: 12, md: 5 }}>
              <AppTextInput
                clearable
                label="Author filter"
                value={filters.author}
                onChange={(e) => setFilters({ ...filters, author: e.currentTarget.value })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 24, sm: 12, md: 5 }}>
              <AppTextInput
                clearable
                label="Path filter"
                value={filters.path}
                onChange={(e) => setFilters({ ...filters, path: e.currentTarget.value })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 6, md: 4 }}>
              <AppTextInput
                clearable
                label="Since (ISO)"
                value={filters.since}
                onChange={(e) => setFilters({ ...filters, since: e.currentTarget.value })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 6, md: 4 }}>
              <AppTextInput
                clearable
                label="Until (ISO)"
                value={filters.until}
                onChange={(e) => setFilters({ ...filters, until: e.currentTarget.value })}
              />
            </Grid.Col>
          </Grid>
        </Stack>
      </Paper>

      <Grid gutter={16} align="flex-start" w="100%">
        <Grid.Col span={{ base: 12, md: 4 }}>
          <Paper withBorder w="100%" p={16}>
            <Stack gap={16}>
              <SectionHeader
                title="Commits"
                count={p.commits.length}
                icon={<IconGitCommit size={15} aria-hidden="true" />}
              />
              {p.loadingCommits && !p.commits.length ? (
                <Stack gap={8}>
                  <Skeleton height={54} />
                  <Skeleton height={54} />
                  <Skeleton height={54} />
                </Stack>
              ) : (
                <Stack gap={8}>
                  {p.commits.map((c) => {
                    const selected = p.selectedSha === c.sha;
                    const titleLine = c.message.split("\n")[0] ?? c.message;
                    return (
                      <Paper
                        key={c.sha}
                        component="button"
                        type="button"
                        withBorder
                        w="100%"
                        p={8}
                        aria-current={selected ? "true" : undefined}
                        bg={selected ? "var(--bg-surface-elevated)" : "var(--bg-surface)"}
                        onClick={() => p.onInspectCommit(c.sha)}
                        style={{
                          textAlign: "left",
                          cursor: "pointer",
                          borderColor: selected ? "var(--color-primary)" : undefined,
                          outline: selected ? "1px solid var(--color-primary)" : undefined
                        }}
                      >
                        <Group justify="space-between" wrap="nowrap" gap={8}>
                          <Badge size="xs" variant={selected ? "filled" : "light"} className="tabular-nums" leftSection={<IconGitCommit size={11} aria-hidden="true" />}>
                            {c.sha.slice(0, 8)}
                          </Badge>
                          <Text size="xs" c="dimmed" className="tabular-nums" truncate>{fmtDate(commitDateOf(c))}</Text>
                        </Group>
                        <Text size="sm" fw={600} mt={8} lineClamp={2}>{titleLine}</Text>
                        <Group justify="space-between" mt={8} gap={8}>
                          <Text size="xs" c="dimmed">{commitAuthorOf(c)}</Text>
                          {c.deployedTo && c.deployedTo.length > 0 && (
                            <Group gap={8}>
                              {c.deployedTo.map((env) => <Badge key={env} size="xs" variant="outline">{env}</Badge>)}
                            </Group>
                          )}
                        </Group>
                      </Paper>
                    );
                  })}
                  {!p.commits.length && <Text size="sm" c="dimmed">No commits to show for this branch.</Text>}
                  {p.hasMore && (
                    <AppButton compact intent="secondary" loading={p.loadingCommits} onClick={p.onMore}>
                      Load older commits
                    </AppButton>
                  )}
                </Stack>
              )}
            </Stack>
          </Paper>
        </Grid.Col>

        <Grid.Col span={{ base: 12, md: 8 }}>
          {p.loadingDetail ? (
            <Paper withBorder w="100%" p={16}>
              <Stack gap={8}>
                <Skeleton height={28} />
                <Skeleton height={120} />
                <Skeleton height={180} />
              </Stack>
            </Paper>
          ) : p.commitDetail ? (
            <Stack gap={16} w="100%">
              <Paper withBorder w="100%" p={16}>
                <Stack gap={8}>
                  <SectionHeader
                    title={p.commitDetail.sha.slice(0, 12)}
                    icon={<IconGitCommit size={15} aria-hidden="true" />}
                    badge={
                      <Group gap={8}>
                        <Badge size="xs" variant="light" color="green" className="tabular-nums">+{p.commitDetail.stats.additions}</Badge>
                        <Badge size="xs" variant="light" color="red" className="tabular-nums">-{p.commitDetail.stats.deletions}</Badge>
                      </Group>
                    }
                    actions={
                      <AppButton
                        compact
                        leftSection={<IconPlayerPlay size={13} aria-hidden="true" />}
                        onClick={() => p.onBuild(selectedCommit ?? { sha: p.commitDetail!.sha, message: p.commitDetail!.message })}
                      >
                        Trigger CI for this commit
                      </AppButton>
                    }
                  />
                  <Text size="sm" style={{ whiteSpace: "pre-wrap" }}>{p.commitDetail.message}</Text>
                  <Text size="xs" c="dimmed" className="tabular-nums">
                    {p.commitDetail.authorName} · {fmtDate(p.commitDetail.authoredAt)}
                  </Text>
                  {p.commitDetail.parents.length > 0 && (
                    <Group gap={8}>
                      <Text size="xs" c="dimmed">Parents:</Text>
                      {p.commitDetail.parents.map((parentSha) => (
                        <AppButton
                          key={parentSha}
                          compact
                          intent="secondary"
                          onClick={() => p.onInspectCommit(parentSha)}
                        >
                          <code className="tabular-nums">{parentSha.slice(0, 8)}</code>
                        </AppButton>
                      ))}
                    </Group>
                  )}
                </Stack>
              </Paper>

              {(p.commitPrs.length > 0 || p.commitWorkflows.length > 0) && (
                <Paper withBorder w="100%" p={16}>
                  <Stack gap={8}>
                    {p.commitPrs.length > 0 && (
                      <Group gap={8} wrap="wrap">
                        <IconGitPullRequest size={14} aria-hidden="true" />
                        <Text size="sm" fw={600}>Pull Requests:</Text>
                        {p.commitPrs.map((pr) => (
                          <Badge key={pr.id} size="xs" variant="light" color={pr.state === "open" ? "green" : "gray"}>
                            #{pr.number} {pr.title} ({pr.state})
                          </Badge>
                        ))}
                      </Group>
                    )}
                    {p.commitWorkflows.length > 0 && (
                      <Group gap={8} wrap="wrap">
                        <IconLock size={14} aria-hidden="true" />
                        <Text size="sm" fw={600}>CI Runs:</Text>
                        {p.commitWorkflows.map((wf) => (
                          <AppButton
                            key={wf.runId}
                            compact
                            intent="subtle"
                            color={wf.conclusion === "success" ? "green" : wf.conclusion === "failure" ? "red" : "olive"}
                            onClick={() => p.onOpenRun?.(wf.runId)}
                          >
                            {wf.name ?? wf.workflowId} #{wf.runNumber} ({wf.conclusion ?? wf.status})
                          </AppButton>
                        ))}
                      </Group>
                    )}
                  </Stack>
                </Paper>
              )}

              {p.commitFiles.length > 0 && (
                <Paper withBorder w="100%" p={16}>
                  <Stack gap={16}>
                    <SectionHeader
                      title="Changed files"
                      count={p.commitFiles.length}
                      icon={<IconFileDiff size={15} aria-hidden="true" />}
                      actions={
                        activeFile ? (
                          <AppButton compact intent="secondary" onClick={() => setActiveFile("")}>
                            Show all files
                          </AppButton>
                        ) : undefined
                      }
                    />
                    <Table.ScrollContainer minWidth={420}>
                      <Table>
                        <Table.Thead>
                          <Table.Tr><Table.Th>File</Table.Th><Table.Th>Status</Table.Th><Table.Th ta="right">Changes</Table.Th></Table.Tr>
                        </Table.Thead>
                        <Table.Tbody>
                          {p.commitFiles.map((f) => (
                            <Table.Tr key={f.filename}>
                              <Table.Td>
                                <AppButton
                                  intent={activeFile === f.filename ? "subtle" : "ghost"}
                                  compact
                                  px={8}
                                  onClick={() => setActiveFile(activeFile === f.filename ? "" : f.filename)}
                                >
                                  <Code>{f.filename}</Code>
                                </AppButton>
                              </Table.Td>
                              <Table.Td><Badge size="xs" variant="outline">{f.status}</Badge></Table.Td>
                              <Table.Td ta="right" className="tabular-nums">+{f.additions} / -{f.deletions}</Table.Td>
                            </Table.Tr>
                          ))}
                        </Table.Tbody>
                      </Table>
                    </Table.ScrollContainer>
                  </Stack>
                </Paper>
              )}

              {p.commitDiff && p.commitDiff.diff && (
                <Paper withBorder w="100%" p={16}>
                  <Stack gap={16}>
                    <SectionHeader
                      title="Diff viewer"
                      count={visibleDiffFiles.length}
                      icon={<IconFileDiff size={15} aria-hidden="true" />}
                      actions={
                        <Group gap={8}>
                          <AppSegmentedControl
                            compact
                            value={diffMode}
                            onChange={(v) => setDiffMode(v as "unified" | "split")}
                            data={[
                              { value: "unified", label: "Unified" },
                              { value: "split", label: "Split" }
                            ]}
                          />
                          <AppSwitch
                            compact
                            label="Wrap lines"
                            checked={wrapLines}
                            onChange={(e) => setWrapLines(e.currentTarget.checked)}
                          />
                          <CopyButton value={p.commitDiff.diff}>
                            {({ copied, copy }) => (
                              <AppButton
                                compact
                                intent="secondary"
                                leftSection={copied ? <IconCheck size={12} aria-hidden="true" /> : <IconCopy size={12} aria-hidden="true" />}
                                onClick={copy}
                              >
                                {copied ? "Copied" : "Copy diff"}
                              </AppButton>
                            )}
                          </CopyButton>
                        </Group>
                      }
                    />
                    {isDiffTruncated && (
                      <NoticeAlert
                        p={UI_SPACE.lg}
                        notice={{
                          ok: false,
                          severity: "warning",
                          text: "Commit diff output reached the server max_diff_bytes limit and was truncated."
                        }}
                      />
                    )}
                    <Stack gap={UI_SPACE.lg}>
                      {visibleDiffFiles.length > 0 ? (
                        visibleDiffFiles.map((file) => (
                          <Box key={file.path}>
                            <Group justify="space-between" mb={UI_SPACE.sm} wrap="wrap" gap={UI_SPACE.sm}>
                              <Text size="sm" fw={600}><code>{file.path}</code></Text>
                              <Text size="xs" c="dimmed" className="tabular-nums">+{file.additions} / -{file.deletions}</Text>
                            </Group>
                            <DiffLinesTable file={file} mode={diffMode} wrap={wrapLines} />
                          </Box>
                        ))
                      ) : (
                        <pre style={{ margin: 0, overflowX: "auto", fontFamily: "var(--mantine-font-family-monospace)", fontSize: "var(--mantine-font-size-xs)" }}>
                          {p.commitDiff.diff}
                        </pre>
                      )}
                    </Stack>
                  </Stack>
                </Paper>
              )}
            </Stack>
          ) : (
            <Paper withBorder w="100%" p={16}>
              <Text size="sm" c="dimmed">Select a commit on the left to inspect changed files, linked pull requests, CI runs, and unified/split diffs.</Text>
            </Paper>
          )}
        </Grid.Col>
      </Grid>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Quick branch compare"
            icon={<IconGitBranch size={15} aria-hidden="true" />}
          />
          <form
            noValidate
            onSubmit={(e) => {
              e.preventDefault();
              setCmpShown(true);
              if (!hasProblems(cmpProblems)) p.onCompare(baseRef, headRef);
            }}
          >
            <Grid gutter={8} align="flex-end">
              <Grid.Col span={{ base: 12, sm: 5 }}>
                <AppSelect
                  label="Base Git Reference"
                  description="Starting branch or tag used as the diff baseline"
                  required
                  searchable
                  error={cmpShown ? cmpProblems.base : undefined}
                  data={branchOptions}
                  value={baseRef || null}
                  onChange={(v) => setBaseRef(v ?? "")}
                />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 5 }}>
                <AppSelect
                  label="Head Git Reference"
                  description="Target branch or tag compared against the baseline"
                  required
                  searchable
                  error={cmpShown ? cmpProblems.head : undefined}
                  data={branchOptions}
                  value={headRef || null}
                  onChange={(v) => setHeadRef(v ?? "")}
                />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 2 }}>
                <AppButton type="submit" intent="secondary" fullWidth>
                  Compare
                </AppButton>
              </Grid.Col>
            </Grid>
          </form>
          {p.compareResult && (
            <Text size="sm" className="tabular-nums">
              Status: {p.compareResult.status} | Ahead {p.compareResult.aheadBy} / Behind {p.compareResult.behindBy} ({p.compareResult.totalCommits} commits)
            </Text>
          )}
        </Stack>
      </Paper>
    </Stack>
  );
}
