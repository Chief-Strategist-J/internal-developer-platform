"use client";

import React, { useMemo, useState } from "react";
import {
  Alert, Badge, Box, Button, Code, CopyButton, Grid, Group, Paper, ScrollArea, SegmentedControl, Select,
  Skeleton, Stack, Switch, Table, Text, TextInput
} from "@mantine/core";
import {
  IconAlertTriangle, IconCheck, IconCopy, IconFileDiff, IconGitCommit, IconGitPullRequest, IconLock,
  IconPlayerPlay, IconShieldCheck
} from "@tabler/icons-react";
import {
  Branch, BranchProtection, Commit, CommitDetail, CommitDiff, CommitFile, CommitFilters, CommitPullRequest,
  CompareResult, ParsedDiffFile, Repository, WorkflowRunDetail
} from "../../models/source-control-integration.model";
import {
  commitAuthorOf, commitDateOf, hasProblems, parseUnifiedDiff, validateCompare
} from "../../controller/source-control-integration.controller";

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
    fontSize: "0.75rem",
    whiteSpace: wrap ? "pre-wrap" : "pre",
    wordBreak: wrap ? "break-word" : "normal",
    fontVariantNumeric: "tabular-nums"
  };

  if (mode === "split") {
    return (
      <ScrollArea type="auto">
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
      </ScrollArea>
    );
  }

  return (
    <ScrollArea type="auto">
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
                <Table.Td w={44} ta="right" className="tabular-nums" style={{ color: "var(--text-secondary)", userSelect: "none" }}>{line.oldLine ?? ""}</Table.Td>
                <Table.Td w={44} ta="right" className="tabular-nums" style={{ color: "var(--text-secondary)", userSelect: "none" }}>{line.newLine ?? ""}</Table.Td>
                <Table.Td>{line.text}</Table.Td>
              </Table.Tr>
            );
          })}
        </Table.Tbody>
      </Table>
    </ScrollArea>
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
    <Stack gap="md">
      <Paper withBorder p="sm" bg="var(--bg-surface-elevated)">
        <Grid columns={24} gutter="xs" align="flex-end">
          <Grid.Col span={{ base: 24, sm: 12, md: 6 }}>
            <Select
              size="xs"
              w="100%"
              label="Branch"
              allowDeselect={false}
              searchable
              data={branchOptions}
              value={p.branch || null}
              onChange={(v) => p.onBranch(v ?? "")}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 24, sm: 12, md: 5 }}>
            <TextInput
              size="xs"
              w="100%"
              label="Author filter"
              placeholder="alice"
              value={filters.author}
              onChange={(e) => setFilters({ ...filters, author: e.currentTarget.value })}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 24, sm: 12, md: 5 }}>
            <TextInput
              size="xs"
              w="100%"
              label="Path filter"
              placeholder="src/api/"
              value={filters.path}
              onChange={(e) => setFilters({ ...filters, path: e.currentTarget.value })}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 6, md: 4 }}>
            <TextInput
              size="xs"
              w="100%"
              label="Since (ISO)"
              placeholder="2026-01-01"
              value={filters.since}
              onChange={(e) => setFilters({ ...filters, since: e.currentTarget.value })}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 6, md: 4 }}>
            <TextInput
              size="xs"
              w="100%"
              label="Until (ISO)"
              placeholder="2026-12-31"
              value={filters.until}
              onChange={(e) => setFilters({ ...filters, until: e.currentTarget.value })}
            />
          </Grid.Col>
        </Grid>
        <Group justify="space-between" mt="xs" wrap="wrap">
          <Group gap="xs">
            <Text size="xs" fw={600}>{p.repo.owner}/{p.repo.name}</Text>
            {p.protection && (
              <Badge
                size="xs"
                variant="light"
                color={p.protection.enforceAdmins ? "olive" : "gray"}
                leftSection={<IconShieldCheck size={11} aria-hidden="true" />}
              >
                {p.protection.requiredApprovals} approvals | force push {p.protection.allowForcePushes ? "allowed" : "blocked"}
              </Badge>
            )}
          </Group>
          {p.onFilterCommits && (
            <Group gap="xs">
              <Button
                size="xs"
                variant="default"
                onClick={() => {
                  const clean: CommitFilters = { author: "", path: "", since: "", until: "" };
                  setFilters(clean);
                  p.onFilterCommits?.(clean);
                }}
              >
                Clear filters
              </Button>
              <Button size="xs" onClick={() => p.onFilterCommits?.(filters)}>
                Apply filters
              </Button>
            </Group>
          )}
        </Group>
      </Paper>

      <Grid gutter="md" align="flex-start">
        <Grid.Col span={{ base: 12, md: 4 }}>
          <Paper withBorder p="sm">
            <Group justify="space-between" mb="xs">
              <Text fw={600} size="sm">Commits ({p.commits.length})</Text>
            </Group>
            {p.loadingCommits && !p.commits.length ? (
              <Stack gap="xs">
                <Skeleton height={54} />
                <Skeleton height={54} />
                <Skeleton height={54} />
              </Stack>
            ) : (
              <Stack gap="xs">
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
                      p="xs"
                      aria-current={selected ? "true" : undefined}
                      bg={selected ? "var(--bg-surface-elevated)" : "var(--bg-surface)"}
                      onClick={() => p.onInspectCommit(c.sha)}
                      style={{
                        textAlign: "left",
                        cursor: "pointer",
                        borderColor: selected ? "var(--color-primary)" : undefined,
                        boxShadow: selected ? "0 0 0 1px var(--color-primary)" : undefined
                      }}
                    >
                      <Group justify="space-between" wrap="nowrap" gap="xs">
                        <Badge size="xs" variant={selected ? "filled" : "light"} leftSection={<IconGitCommit size={11} aria-hidden="true" />}>
                          {c.sha.slice(0, 8)}
                        </Badge>
                        <Text size="xs" c="dimmed" truncate>{fmtDate(commitDateOf(c))}</Text>
                      </Group>
                      <Text size="xs" fw={600} mt={4} lineClamp={2}>{titleLine}</Text>
                      <Group justify="space-between" mt={4}>
                        <Text size="xs" c="dimmed">{commitAuthorOf(c)}</Text>
                        {c.deployedTo && c.deployedTo.length > 0 && (
                          <Group gap={4}>
                            {c.deployedTo.map((env) => <Badge key={env} size="xs" variant="outline">{env}</Badge>)}
                          </Group>
                        )}
                      </Group>
                    </Paper>
                  );
                })}
                {!p.commits.length && <Text size="sm" c="dimmed">No commits to show for this branch.</Text>}
                {p.hasMore && (
                  <Button size="xs" variant="default" loading={p.loadingCommits} onClick={p.onMore}>
                    Load older commits
                  </Button>
                )}
              </Stack>
            )}
          </Paper>
        </Grid.Col>

        <Grid.Col span={{ base: 12, md: 8 }}>
          {p.loadingDetail ? (
            <Paper withBorder p="sm">
              <Stack gap="xs">
                <Skeleton height={28} />
                <Skeleton height={120} />
                <Skeleton height={180} />
              </Stack>
            </Paper>
          ) : p.commitDetail ? (
            <Stack gap="sm">
              <Paper withBorder p="sm">
                <Group justify="space-between" align="flex-start" wrap="wrap">
                  <Box style={{ flex: 1, minWidth: 220 }}>
                    <Group gap="xs">
                      <Text fw={700} size="sm"><code>{p.commitDetail.sha.slice(0, 12)}</code></Text>
                      <Badge size="xs" variant="light" color="green">+{p.commitDetail.stats.additions}</Badge>
                      <Badge size="xs" variant="light" color="red">-{p.commitDetail.stats.deletions}</Badge>
                    </Group>
                    <Text size="sm" mt={4} style={{ whiteSpace: "pre-wrap" }}>{p.commitDetail.message}</Text>
                    <Text size="xs" c="dimmed" mt={4}>
                      {p.commitDetail.authorName} · {fmtDate(p.commitDetail.authoredAt)}
                    </Text>
                    {p.commitDetail.parents.length > 0 && (
                      <Group gap="xs" mt="xs">
                        <Text size="xs" c="dimmed">Parents:</Text>
                        {p.commitDetail.parents.map((parentSha) => (
                          <Button
                            key={parentSha}
                            size="compact-xs"
                            variant="default"
                            onClick={() => p.onInspectCommit(parentSha)}
                          >
                            <code>{parentSha.slice(0, 8)}</code>
                          </Button>
                        ))}
                      </Group>
                    )}
                  </Box>
                  <Button
                    size="xs"
                    leftSection={<IconPlayerPlay size={13} aria-hidden="true" />}
                    onClick={() => p.onBuild(selectedCommit ?? { sha: p.commitDetail!.sha, message: p.commitDetail!.message })}
                  >
                    Trigger CI for this commit
                  </Button>
                </Group>
              </Paper>

              {(p.commitPrs.length > 0 || p.commitWorkflows.length > 0) && (
                <Paper withBorder p="sm">
                  <Stack gap="xs">
                    {p.commitPrs.length > 0 && (
                      <Group gap="xs" wrap="wrap">
                        <IconGitPullRequest size={14} aria-hidden="true" />
                        <Text size="xs" fw={600}>Pull Requests:</Text>
                        {p.commitPrs.map((pr) => (
                          <Badge key={pr.id} size="xs" variant="light" color={pr.state === "open" ? "green" : "gray"}>
                            #{pr.number} {pr.title} ({pr.state})
                          </Badge>
                        ))}
                      </Group>
                    )}
                    {p.commitWorkflows.length > 0 && (
                      <Group gap="xs" wrap="wrap">
                        <IconLock size={14} aria-hidden="true" />
                        <Text size="xs" fw={600}>CI Runs:</Text>
                        {p.commitWorkflows.map((wf) => (
                          <Button
                            key={wf.runId}
                            size="compact-xs"
                            variant="light"
                            color={wf.conclusion === "success" ? "green" : wf.conclusion === "failure" ? "red" : "olive"}
                            onClick={() => p.onOpenRun?.(wf.runId)}
                          >
                            {wf.name ?? wf.workflowId} #{wf.runNumber} ({wf.conclusion ?? wf.status})
                          </Button>
                        ))}
                      </Group>
                    )}
                  </Stack>
                </Paper>
              )}

              {p.commitFiles.length > 0 && (
                <Paper withBorder p="sm">
                  <Group justify="space-between" mb="xs">
                    <Group gap="xs">
                      <IconFileDiff size={15} aria-hidden="true" />
                      <Text size="sm" fw={600}>Changed files ({p.commitFiles.length})</Text>
                    </Group>
                    {activeFile && (
                      <Button size="compact-xs" variant="default" onClick={() => setActiveFile("")}>
                        Show all files
                      </Button>
                    )}
                  </Group>
                  <Table.ScrollContainer minWidth={420}>
                    <Table striped highlightOnHover>
                      <Table.Thead><Table.Tr><Table.Th>File</Table.Th><Table.Th>Status</Table.Th><Table.Th ta="right">Changes</Table.Th></Table.Tr></Table.Thead>
                      <Table.Tbody>
                        {p.commitFiles.map((f) => (
                          <Table.Tr key={f.filename}>
                            <Table.Td>
                              <Button
                                variant={activeFile === f.filename ? "light" : "subtle"}
                                size="compact-xs"
                                px={4}
                                ml={-4}
                                onClick={() => setActiveFile(activeFile === f.filename ? "" : f.filename)}
                              >
                                <Code>{f.filename}</Code>
                              </Button>
                            </Table.Td>
                            <Table.Td><Badge size="xs" variant="outline">{f.status}</Badge></Table.Td>
                            <Table.Td ta="right" className="tabular-nums">+{f.additions} / -{f.deletions}</Table.Td>
                          </Table.Tr>
                        ))}
                      </Table.Tbody>
                    </Table>
                  </Table.ScrollContainer>
                </Paper>
              )}

              {p.commitDiff && p.commitDiff.diff && (
                <Paper withBorder p="sm">
                  <Group justify="space-between" mb="xs" wrap="wrap">
                    <Text size="sm" fw={600}>Diff viewer</Text>
                    <Group gap="xs">
                      <SegmentedControl
                        size="xs"
                        value={diffMode}
                        onChange={(v) => setDiffMode(v as "unified" | "split")}
                        data={[
                          { value: "unified", label: "Unified" },
                          { value: "split", label: "Split" }
                        ]}
                      />
                      <Switch
                        size="xs"
                        label="Wrap lines"
                        checked={wrapLines}
                        onChange={(e) => setWrapLines(e.currentTarget.checked)}
                      />
                      <CopyButton value={p.commitDiff.diff}>
                        {({ copied, copy }) => (
                          <Button
                            size="xs"
                            variant="default"
                            leftSection={copied ? <IconCheck size={12} aria-hidden="true" /> : <IconCopy size={12} aria-hidden="true" />}
                            onClick={copy}
                          >
                            {copied ? "Copied" : "Copy diff"}
                          </Button>
                        )}
                      </CopyButton>
                    </Group>
                  </Group>
                  {isDiffTruncated && (
                    <Alert
                      role="alert"
                      color="orange"
                      mb="xs"
                      icon={<IconAlertTriangle size={15} aria-hidden="true" />}
                    >
                      Commit diff output reached the server max_diff_bytes limit and was truncated.
                    </Alert>
                  )}
                  <Stack gap="sm">
                    {visibleDiffFiles.length > 0 ? (
                      visibleDiffFiles.map((file) => (
                        <Box key={file.path}>
                          <Group justify="space-between" mb={4}>
                            <Text size="xs" fw={600}><code>{file.path}</code></Text>
                            <Text size="xs" c="dimmed">+{file.additions} / -{file.deletions}</Text>
                          </Group>
                          <DiffLinesTable file={file} mode={diffMode} wrap={wrapLines} />
                        </Box>
                      ))
                    ) : (
                      <pre style={{ margin: 0, overflowX: "auto", fontFamily: "var(--mantine-font-family-monospace)", fontSize: "0.75rem" }}>
                        {p.commitDiff.diff}
                      </pre>
                    )}
                  </Stack>
                </Paper>
              )}
            </Stack>
          ) : (
            <Paper withBorder p="md">
              <Text size="sm" c="dimmed">Select a commit on the left to inspect changed files, linked pull requests, CI runs, and unified/split diffs.</Text>
            </Paper>
          )}
        </Grid.Col>
      </Grid>

      <Paper withBorder p="sm">
        <Text fw={600} size="sm" mb="xs">Quick branch compare</Text>
        <form
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            setCmpShown(true);
            if (!hasProblems(cmpProblems)) p.onCompare(baseRef, headRef);
          }}
        >
          <Grid gutter="xs" align="flex-end">
            <Grid.Col span={{ base: 12, sm: 5 }}>
              <Select
                size="xs"
                w="100%"
                label="Base ref"
                required
                searchable
                error={cmpShown ? cmpProblems.base : undefined}
                data={branchOptions}
                value={baseRef || null}
                onChange={(v) => setBaseRef(v ?? "")}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 5 }}>
              <Select
                size="xs"
                w="100%"
                label="Head ref"
                required
                searchable
                error={cmpShown ? cmpProblems.head : undefined}
                data={branchOptions}
                value={headRef || null}
                onChange={(v) => setHeadRef(v ?? "")}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 2 }}>
              <Button type="submit" size="xs" variant="default" fullWidth>
                Compare
              </Button>
            </Grid.Col>
          </Grid>
        </form>
        {p.compareResult && (
          <Text size="xs" mt="xs">
            Status: {p.compareResult.status} | Ahead {p.compareResult.aheadBy} / Behind {p.compareResult.behindBy} ({p.compareResult.totalCommits} commits)
          </Text>
        )}
      </Paper>
    </Stack>
  );
}
