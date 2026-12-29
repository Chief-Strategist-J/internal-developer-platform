"use client";

import { useEffect, useState } from "react";
import {
  Alert, Badge, Code, Drawer, Grid, Group, Modal, Paper, ScrollArea, Skeleton,
  Stack, Table, Text
} from "@mantine/core";
import {
  IconCloudDownload, IconGitBranch, IconGitCompare, IconKey, IconLock, IconPlus, IconRefresh, IconShieldCheck, IconTrash
} from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../../shared/theme/theme";
import { AppButton } from "../../../../shared/ui/action-button";
import { AppAutocomplete, AppCheckbox, AppCheckboxGroup, AppSelect, AppTagsInput, AppTextInput } from "../../../../shared/ui/inputs";
import { SectionHeader } from "../../../../shared/ui/section-header";
import {
  hasProblems, validateCompare, validateRepository
} from "../../controller/source-control-integration.controller";
import {
  Branch, BRANCH_POLICIES, BranchProtection, CompareResult, Connection, Organization, RemoteRepository,
  Repository, RepositoryDraft, STATE_LABEL, SyncRepositoriesDraft
} from "../../models/source-control-integration.model";

export interface RepositoriesPanelProps {
  connections: readonly Connection[];
  repos: readonly Repository[];
  selectedRepo: Repository | undefined;
  branches: readonly Branch[];
  branch: string;
  branchDetail: Branch | null;
  protection: BranchProtection | null;
  compareResult: CompareResult | null;
  orgs: readonly Organization[];
  remoteRepos: readonly RemoteRepository[];
  busy: boolean;
  loadingRepos?: boolean;
  loadingOrgs?: boolean;
  loadingRemote?: boolean;
  loadingBranches?: boolean;
  loadingCompare?: boolean;
  hasMoreRepos?: boolean;
  hasMoreOrgs?: boolean;
  hasMoreRemote?: boolean;
  hasMoreBranches?: boolean;
  onLoadMoreRepos?: () => void;
  onLoadOrgs: (connectionId: string, append?: boolean) => void;
  onLoadRemote: (connectionId: string, opts?: { org?: string; hard?: boolean; append?: boolean }) => void;
  onSyncRepos: (connectionId: string, draft: SyncRepositoriesDraft) => Promise<boolean>;
  onRegister: (draft: RepositoryDraft) => Promise<boolean>;
  onDelete: (repo: Repository) => Promise<boolean>;
  onRotateWebhook: (repo: Repository) => Promise<boolean>;
  onOpenCommits: (repo: Repository) => void;
  onOpenActions: (repo: Repository) => void;
  onSelectBranch: (branch: string) => void;
  onLoadMoreBranches?: () => void;
  onCompare: (base: string, head: string) => void;
  onInspectCommit: (sha: string) => void;
}

export function RepositoriesPanel(p: RepositoriesPanelProps) {
  const [search, setSearch] = useState("");
  const [connFilter, setConnFilter] = useState("");
  const [stateFilter, setStateFilter] = useState("");
  const [registerOpen, setRegisterOpen] = useState(false);
  const [syncOpen, setSyncOpen] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState<Repository | null>(null);
  const [confirmRotate, setConfirmRotate] = useState<Repository | null>(null);

  const [regDraft, setRegDraft] = useState<RepositoryDraft>({
    connectionId: "",
    owner: "",
    name: "",
    serviceRef: "",
    purposes: [],
    branchPolicy: "pr-only",
    protectedBranches: ["main"]
  });
  const [regShown, setRegShown] = useState(false);

  const [syncConnId, setSyncConnId] = useState("");
  const [syncDraft, setSyncDraft] = useState<SyncRepositoriesDraft>({
    org: "",
    branchPolicy: "pr-only",
    purposes: ["read", "webhook"]
  });

  const [baseRef, setBaseRef] = useState("");
  const [headRef, setHeadRef] = useState("");
  const [cmpShown, setCmpShown] = useState(false);

  // With one connection or one owner there is nothing to choose.
  const onlyConnection = p.connections.length === 1 ? p.connections[0]!.publicId : "";
  const onlyOwner = new Set(p.remoteRepos.map((r) => r.owner)).size === 1 ? p.remoteRepos[0]!.owner : "";
  useEffect(() => {
    if (registerOpen && onlyConnection && !regDraft.connectionId) pickRegConn(onlyConnection);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [registerOpen, onlyConnection]);
  useEffect(() => {
    if (registerOpen && onlyOwner) setRegDraft((d) => (d.owner ? d : { ...d, owner: onlyOwner }));
  }, [registerOpen, onlyOwner]);

  const activeConn = p.connections.find((c) => c.publicId === regDraft.connectionId);
  const regProblems = validateRepository(regDraft, activeConn);
  const cmpProblems = validateCompare(baseRef, headRef);

  const filteredRepos = p.repos.filter((r) => {
    if (connFilter && r.connectionId !== connFilter) return false;
    if (stateFilter && r.state !== stateFilter) return false;
    if (search.trim()) {
      const q = search.trim().toLowerCase();
      return `${r.owner}/${r.name} ${r.serviceRef ?? ""}`.toLowerCase().includes(q);
    }
    return true;
  });

  const branchOptions = p.branches.map((b) => ({
    value: b.name,
    label: `${b.name}${b.isDefault ? " (default)" : ""}${b.protected ? " [protected]" : ""}`
  }));

  const remoteOwners = [...new Set(p.remoteRepos.map((r) => r.owner))];
  const remoteNames = p.remoteRepos.filter((r) => r.owner === regDraft.owner).map((r) => r.name);

  const pickRegConn = (cid: string) => {
    const scopes = p.connections.find((c) => c.publicId === cid)?.scopes ?? [];
    setRegDraft({ ...regDraft, connectionId: cid, owner: "", name: "", purposes: scopes.filter((s) => syncDraft.purposes.includes(s)) });
    if (cid) p.onLoadRemote(cid, { hard: false });
  };

  const openSyncDrawer = () => {
    const cid = connFilter || p.connections.find((c) => c.state === "ACTIVE")?.publicId || p.connections[0]?.publicId || "";
    setSyncConnId(cid);
    setSyncOpen(true);
    if (cid) {
      p.onLoadOrgs(cid);
      p.onLoadRemote(cid);
    }
  };

  const syncConn = p.connections.find((c) => c.publicId === syncConnId);

  return (
    <Stack gap={16} w="100%">
      <Paper withBorder w="100%" p={16} radius="lg" bg="var(--bg-surface)">
        <Stack gap={12}>
          <SectionHeader
            title="Registered repositories"
            count={filteredRepos.length}
            icon={<IconGitBranch size={15} aria-hidden="true" />}
            actions={
              <Group gap={8} wrap="wrap">
                <AppButton
                  compact
                  intent="secondary"
                  leftSection={<IconCloudDownload size={13} aria-hidden="true" />}
                  onClick={openSyncDrawer}
                >
                  Sync from Org
                </AppButton>
                <AppButton
                  compact
                  leftSection={<IconPlus size={13} aria-hidden="true" />}
                  onClick={() => {
                    setRegShown(false);
                    setRegisterOpen(true);
                  }}
                >
                  Register repository
                </AppButton>
              </Group>
            }
          />
          <Grid gutter={8} align="flex-end" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
            <Grid.Col span={{ base: 12, sm: 4, md: 6 }}>
              <AppTextInput
                isSearch
                clearable
                label="Search repositories"
                placeholder="owner/repo or serviceRef"
                value={search}
                onChange={(e) => setSearch(e.currentTarget.value)}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 4, md: 3 }}>
              <AppSelect
                searchable
                label="Connection filter"
                clearable
                data={p.connections.map((c) => ({ value: c.publicId, label: c.name }))}
                value={connFilter || null}
                onChange={(v) => setConnFilter(v ?? "")}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 4, md: 3 }}>
              <AppSelect
                searchable
                label="State filter"
                clearable
                data={["ACTIVE", "DEGRADED", "REMOVED"]}
                value={stateFilter || null}
                onChange={(v) => setStateFilter(v ?? "")}
              />
            </Grid.Col>
          </Grid>

          {p.loadingRepos && p.repos.length === 0 ? (
            <Stack gap={8}>
              <Skeleton height={34} />
              <Skeleton height={34} />
            </Stack>
          ) : (
            <Table.ScrollContainer minWidth={820}>
              <Table>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>Repository</Table.Th>
                    <Table.Th>Service Reference</Table.Th>
                    <Table.Th>Branch Policy</Table.Th>
                    <Table.Th>Capabilities</Table.Th>
                    <Table.Th>Webhook</Table.Th>
                    <Table.Th>State</Table.Th>
                    <Table.Th ta="right">Actions</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {filteredRepos.map((r) => {
                    const stateColor = r.state === "ACTIVE" ? "green" : r.state === "DEGRADED" ? "orange" : "gray";
                    const stateLabel = r.state === "ACTIVE" ? "Active" : r.state === "DEGRADED" ? "Degraded" : r.state === "REMOVED" ? "Removed" : r.state;
                    return (
                      <Table.Tr key={r.publicId}>
                        <Table.Td>
                          <Text size="sm" fw={600} ff="var(--mantine-font-family-monospace)" style={{ letterSpacing: "-0.01em" }}>
                            {r.owner}/{r.name}
                          </Text>
                        </Table.Td>
                        <Table.Td>{r.serviceRef ? <Code className="tabular-nums">{r.serviceRef}</Code> : "—"}</Table.Td>
                        <Table.Td><Badge size="xs" radius="sm" variant="light">{r.branchPolicy ?? "pr-only"}</Badge></Table.Td>
                        <Table.Td>
                          <Group gap={6} wrap="wrap">
                            {r.capabilities.length ? r.capabilities.map((cap) => (
                              <Badge key={cap} size="xs" radius="sm" variant="outline">{cap}</Badge>
                            )) : <Text size="xs" c="dimmed">none</Text>}
                          </Group>
                        </Table.Td>
                        <Table.Td><Text size="xs" c="var(--text-secondary)">{r.webhookStatus || "active"}</Text></Table.Td>
                        <Table.Td><Badge size="xs" radius="sm" variant="dot" color={stateColor}>{stateLabel}</Badge></Table.Td>
                        <Table.Td ta="right">
                          <Group gap={6} justify="flex-end" wrap="nowrap">
                            <AppButton compact intent="secondary" onClick={() => p.onOpenCommits(r)}>
                              Commits
                            </AppButton>
                            <AppButton compact intent="secondary" onClick={() => p.onOpenActions(r)}>
                              Actions
                            </AppButton>
                            <AppButton
                              compact
                              intent="secondary"
                              leftSection={<IconKey size={11} aria-hidden="true" />}
                              onClick={() => setConfirmRotate(r)}
                            >
                              Rotate secret
                            </AppButton>
                            <AppButton
                              compact
                              intent="danger"
                              leftSection={<IconTrash size={11} aria-hidden="true" />}
                              onClick={() => setConfirmDelete(r)}
                            >
                              Remove
                            </AppButton>
                          </Group>
                        </Table.Td>
                      </Table.Tr>
                    );
                  })}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          )}
          {!filteredRepos.length && !p.loadingRepos && <Text size="sm" c="dimmed">No repositories match the current filters.</Text>}
          {p.hasMoreRepos && p.onLoadMoreRepos && (
            <AppButton compact intent="secondary" loading={p.loadingRepos} onClick={p.onLoadMoreRepos}>
              Load more repositories
            </AppButton>
          )}
        </Stack>
      </Paper>

      {p.selectedRepo && (
        <Grid gutter={16} align="flex-start" w="100%">
          <Grid.Col span={{ base: 12, lg: 6 }}>
            <Paper withBorder w="100%" p={16}>
              <Stack gap={16}>
                <SectionHeader
                  title={`Branches for ${p.selectedRepo.owner}/${p.selectedRepo.name}`}
                  count={p.branches.length}
                  icon={<IconGitBranch size={15} aria-hidden="true" />}
                />
                {p.loadingBranches && !p.branches.length ? (
                  <Stack gap={8}><Skeleton height={28} /><Skeleton height={28} /></Stack>
                ) : (
                  <Table.ScrollContainer minWidth={400}>
                    <Table>
                      <Table.Thead>
                        <Table.Tr><Table.Th>Branch</Table.Th><Table.Th>HEAD SHA</Table.Th><Table.Th>Flags</Table.Th></Table.Tr>
                      </Table.Thead>
                      <Table.Tbody>
                        {p.branches.map((b) => (
                          <Table.Tr key={b.name}>
                            <Table.Td>
                              <AppButton
                                intent={b.name === p.branch ? "subtle" : "ghost"}
                                compact
                                onClick={() => p.onSelectBranch(b.name)}
                              >
                                <Text component="span" ff="var(--mantine-font-family-monospace)" size="xs" fw={500}>
                                  {b.name}
                                </Text>
                              </AppButton>
                            </Table.Td>
                            <Table.Td><Code className="tabular-nums">{(b.commitSha ?? b.headSha ?? "").slice(0, 10) || "—"}</Code></Table.Td>
                            <Table.Td>
                              <Group gap={8}>
                                {b.isDefault && <Badge size="xs" variant="light" color="olive">default</Badge>}
                                {b.protected && (
                                  <Badge size="xs" variant="light" color="orange" leftSection={<IconLock size={10} aria-hidden="true" />}>
                                    protected
                                  </Badge>
                                )}
                              </Group>
                            </Table.Td>
                          </Table.Tr>
                        ))}
                      </Table.Tbody>
                    </Table>
                  </Table.ScrollContainer>
                )}
                {p.hasMoreBranches && p.onLoadMoreBranches && (
                  <AppButton compact intent="secondary" loading={p.loadingBranches} onClick={p.onLoadMoreBranches}>
                    Load more branches
                  </AppButton>
                )}
              </Stack>
            </Paper>
          </Grid.Col>

          <Grid.Col span={{ base: 12, lg: 6 }}>
            <Stack gap={16}>
              <Paper withBorder w="100%" p={16}>
                <Stack gap={16}>
                  <SectionHeader
                    title={`Branch protection matrix${p.branch ? ` (${p.branch})` : ""}`}
                    icon={<IconShieldCheck size={15} aria-hidden="true" />}
                  />
                  {p.branchDetail && (
                    <Text size="xs" c="dimmed" className="tabular-nums">
                      HEAD: <code>{p.branchDetail.commitSha?.slice(0, 12) || "—"}</code> | Protected: {p.branchDetail.protected ? "Yes" : "No"}
                    </Text>
                  )}
                  {p.protection ? (
                    <Table.ScrollContainer minWidth={480}>
                      <Table withColumnBorders>
                        <Table.Tbody>
                          <Table.Tr><Table.Td>Required approvals</Table.Td><Table.Td className="tabular-nums"><strong>{p.protection.requiredApprovals}</strong></Table.Td></Table.Tr>
                          <Table.Tr><Table.Td>Enforce admins</Table.Td><Table.Td><Badge size="xs" variant="light" color={p.protection.enforceAdmins ? "green" : "gray"}>{p.protection.enforceAdmins ? "Yes" : "No"}</Badge></Table.Td></Table.Tr>
                          <Table.Tr><Table.Td>Require code owner review</Table.Td><Table.Td><Badge size="xs" variant="light" color={p.protection.requireCodeOwnerReview ? "green" : "gray"}>{p.protection.requireCodeOwnerReview ? "Yes" : "No"}</Badge></Table.Td></Table.Tr>
                          <Table.Tr><Table.Td>Allow force pushes</Table.Td><Table.Td><Badge size="xs" variant="light" color={p.protection.allowForcePushes ? "orange" : "green"}>{p.protection.allowForcePushes ? "Allowed" : "Blocked"}</Badge></Table.Td></Table.Tr>
                          <Table.Tr><Table.Td>Allow deletions</Table.Td><Table.Td><Badge size="xs" variant="light" color={p.protection.allowDeletions ? "orange" : "green"}>{p.protection.allowDeletions ? "Allowed" : "Blocked"}</Badge></Table.Td></Table.Tr>
                          <Table.Tr>
                            <Table.Td>Required status checks</Table.Td>
                            <Table.Td>{p.protection.requiredStatusChecks?.length ? p.protection.requiredStatusChecks.join(", ") : "None"}</Table.Td>
                          </Table.Tr>
                        </Table.Tbody>
                      </Table>
                    </Table.ScrollContainer>
                  ) : (
                    <Alert role="status" variant="light" color={THEME_STATUS_COLOR.neutral}>
                      No protection rule configured for this branch.
                    </Alert>
                  )}
                </Stack>
              </Paper>

              <Paper withBorder w="100%" p={16}>
                <Stack gap={16}>
                  <SectionHeader
                    title="Git Reference compare"
                    icon={<IconGitCompare size={15} aria-hidden="true" />}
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
                          description="Baseline branch compared against the head branch"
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
                          description="Target branch containing incoming commits"
                          required
                          searchable
                          error={cmpShown ? cmpProblems.head : undefined}
                          data={branchOptions}
                          value={headRef || null}
                          onChange={(v) => setHeadRef(v ?? "")}
                        />
                      </Grid.Col>
                      <Grid.Col span={{ base: 12, sm: 2 }}>
                        <AppButton
                          type="submit"
                          intent="secondary"
                          fullWidth
                          loading={p.loadingCompare}
                        >
                          Compare
                        </AppButton>
                      </Grid.Col>
                    </Grid>
                  </form>
                  {p.compareResult && (
                    <Stack gap={8}>
                      <Text size="sm" className="tabular-nums">
                        Status: <strong>{p.compareResult.status}</strong> | Ahead {p.compareResult.aheadBy} / Behind {p.compareResult.behindBy} ({p.compareResult.totalCommits} commits)
                      </Text>
                      {p.compareResult.commits.map((c) => (
                        <Group key={c.sha} justify="space-between" wrap="nowrap" gap={8}>
                          <AppButton intent="ghost" compact onClick={() => p.onInspectCommit(c.sha)}>
                            <code className="tabular-nums">{c.sha.slice(0, 8)}</code>
                          </AppButton>
                          <Text size="sm" truncate style={{ flex: 1 }}>{c.message}</Text>
                        </Group>
                      ))}
                    </Stack>
                  )}
                </Stack>
              </Paper>
            </Stack>
          </Grid.Col>
        </Grid>
      )}

      <Modal
        opened={registerOpen}
        onClose={() => setRegisterOpen(false)}
        title="Register repository"
        centered
        size="lg"
        trapFocus
        closeOnEscape
      >
        <form
          noValidate
          onSubmit={(ev) => {
            ev.preventDefault();
            setRegShown(true);
            if (!hasProblems(regProblems)) {
              void p.onRegister(regDraft).then((ok) => {
                if (ok) setRegisterOpen(false);
              });
            }
          }}
        >
          <Stack gap={16}>
            <AppSelect
              searchable
              label="Connection"
              required
              error={regShown ? regProblems.connectionId : undefined}
              data={p.connections.map((c) => ({ value: c.publicId, label: `${c.name} (${STATE_LABEL[c.state]})` }))}
              value={regDraft.connectionId || null}
              onChange={(v) => pickRegConn(v ?? "")}
            />
            <Grid gutter={16} align="flex-start">
              <Grid.Col span={{ base: 12, sm: 6 }}>
                <AppAutocomplete
                  label="Owner or organization"
                  required
                  error={regShown ? regProblems.owner : undefined}
                  disabled={p.loadingRemote}
                  loading={p.loadingRemote}
                  placeholder={p.loadingRemote ? "Loading..." : undefined}
                  data={remoteOwners}
                  value={regDraft.owner}
                  onChange={(v) => setRegDraft({ ...regDraft, owner: v })}
                />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 6 }}>
                <AppAutocomplete
                  label="Repository name"
                  required
                  error={regShown ? regProblems.name : undefined}
                  disabled={!regDraft.owner.trim()}
                  data={remoteNames}
                  value={regDraft.name}
                  onChange={(v) => setRegDraft({ ...regDraft, name: v })}
                />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 6 }}>
                <AppTextInput
                  clearable
                  label="Service ref (optional)"
                  description="Optional service key such as infrastructure-as-code"
                  value={regDraft.serviceRef ?? ""}
                  onChange={(e) => setRegDraft({ ...regDraft, serviceRef: e.currentTarget.value })}
                />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 6 }}>
                <AppSelect
                  searchable
                  label="Branch policy"
                  data={BRANCH_POLICIES.map((bp) => ({ value: bp, label: bp }))}
                  value={regDraft.branchPolicy ?? "pr-only"}
                  onChange={(v) => setRegDraft({ ...regDraft, branchPolicy: v ?? "pr-only" })}
                />
              </Grid.Col>
            </Grid>
            <AppTagsInput
              clearable
              label="Protected branches"
              description="Press Enter after each branch pattern."
              value={[...(regDraft.protectedBranches ?? [])]}
              onChange={(vals) => setRegDraft({ ...regDraft, protectedBranches: vals })}
            />
            <AppCheckboxGroup
              label="Purposes"
              required
              error={regShown ? regProblems.purposes : undefined}
              value={[...regDraft.purposes]}
              onChange={(v) => setRegDraft({ ...regDraft, purposes: v })}
            >
              <Group mt={8} gap={16}>{(activeConn?.scopes ?? []).map((c) => <AppCheckbox key={c} value={c} label={c} />)}</Group>
            </AppCheckboxGroup>
            <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton
                type="button"
                intent="subtle"
                disabled={!regDraft.connectionId}
                loading={p.loadingRemote}
                leftSection={<IconRefresh size={12} aria-hidden="true" />}
                onClick={() => p.onLoadRemote(regDraft.connectionId, { hard: true })}
              >
                Rescan remote
              </AppButton>
              <AppButton type="button" intent="secondary" onClick={() => setRegisterOpen(false)}>Cancel</AppButton>
              <AppButton type="submit" loading={p.busy}>Register</AppButton>
            </Group>
          </Stack>
        </form>
      </Modal>

      <Drawer
        opened={syncOpen}
        onClose={() => setSyncOpen(false)}
        title="Sync repositories from organization"
        position="right"
        size="lg"
        trapFocus
        closeOnEscape
      >
        <Stack gap={16}>
          <AppSelect
            searchable
            label="Connection"
            required
            data={p.connections.map((c) => ({ value: c.publicId, label: `${c.name} (${STATE_LABEL[c.state]})` }))}
            value={syncConnId || null}
            onChange={(v) => {
              const next = v ?? "";
              setSyncConnId(next);
              if (next) {
                p.onLoadOrgs(next);
                p.onLoadRemote(next);
              }
            }}
          />
          <Grid gutter={16} align="flex-start">
            <Grid.Col span={{ base: 12, sm: 6 }}>
              <AppSelect
                label="Organization (optional)"
                clearable
                searchable
                disabled={p.loadingOrgs || !syncConnId}
                loading={p.loadingOrgs}
                data={p.orgs.map((o) => ({ value: o.login, label: o.login }))}
                value={syncDraft.org || null}
                onChange={(v) => {
                  const org = v ?? "";
                  setSyncDraft({ ...syncDraft, org });
                  if (syncConnId) p.onLoadRemote(syncConnId, { org });
                }}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 6 }}>
              <AppSelect
                searchable
                label="Default branch policy"
                data={BRANCH_POLICIES.map((bp) => ({ value: bp, label: bp }))}
                value={syncDraft.branchPolicy}
                onChange={(v) => setSyncDraft({ ...syncDraft, branchPolicy: v ?? "pr-only" })}
              />
            </Grid.Col>
          </Grid>
          <AppCheckboxGroup
            label="Purposes to grant"
            value={[...syncDraft.purposes]}
            onChange={(v) => setSyncDraft({ ...syncDraft, purposes: v })}
          >
            <Group mt={8} gap={16}>{(syncConn?.scopes ?? ["read", "webhook"]).map((s) => <AppCheckbox key={s} value={s} label={s} />)}</Group>
          </AppCheckboxGroup>
          <Text size="sm" fw={600} className="tabular-nums">Discovered remote repositories ({p.remoteRepos.length})</Text>
          {p.loadingRemote && !p.remoteRepos.length ? (
            <Stack gap={8}><Skeleton height={28} /><Skeleton height={28} /></Stack>
          ) : (
            <ScrollArea.Autosize mah={320} type="auto">
              <Table.ScrollContainer minWidth={380}>
                <Table>
                  <Table.Thead><Table.Tr><Table.Th>Repository</Table.Th><Table.Th>Default branch</Table.Th><Table.Th>Visibility</Table.Th></Table.Tr></Table.Thead>
                  <Table.Tbody>
                    {p.remoteRepos.map((rr) => (
                      <Table.Tr key={`${rr.owner}/${rr.name}`}>
                        <Table.Td>{rr.fullName ?? `${rr.owner}/${rr.name}`}</Table.Td>
                        <Table.Td><Code>{rr.defaultBranch ?? "main"}</Code></Table.Td>
                        <Table.Td>{rr.private ? "Private" : "Public"}</Table.Td>
                      </Table.Tr>
                    ))}
                  </Table.Tbody>
                </Table>
              </Table.ScrollContainer>
            </ScrollArea.Autosize>
          )}
          {p.hasMoreRemote && syncConnId && (
            <AppButton
              compact
              intent="secondary"
              loading={p.loadingRemote}
              onClick={() => p.onLoadRemote(syncConnId, { org: syncDraft.org, append: true })}
            >
              Load more remote repositories
            </AppButton>
          )}
          <Group justify="flex-end" gap={8} pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
            <AppButton intent="secondary" onClick={() => setSyncOpen(false)}>
              Cancel
            </AppButton>
            <AppButton
              disabled={!syncConnId}
              loading={p.busy}
              onClick={() => {
                void p.onSyncRepos(syncConnId, syncDraft).then((ok) => {
                  if (ok) setSyncOpen(false);
                });
              }}
            >
              Sync repositories now
            </AppButton>
          </Group>
        </Stack>
      </Drawer>

      <Modal
        opened={confirmRotate !== null}
        onClose={() => setConfirmRotate(null)}
        title={confirmRotate ? `Rotate webhook secret for ${confirmRotate.owner}/${confirmRotate.name}?` : ""}
        centered
        trapFocus
        closeOnEscape
      >
        {confirmRotate && (
          <Stack gap={16}>
            <Text size="sm">
              Generates a new webhook secret in Secrets, updates the provider webhook, and retains the previous secret during the configured overlap window.
            </Text>
            <Group justify="flex-end" gap={8} pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton intent="secondary" data-autofocus onClick={() => setConfirmRotate(null)}>Cancel</AppButton>
              <AppButton
                loading={p.busy}
                onClick={() => {
                  const target = confirmRotate;
                  setConfirmRotate(null);
                  void p.onRotateWebhook(target);
                }}
              >
                Rotate secret
              </AppButton>
            </Group>
          </Stack>
        )}
      </Modal>

      <Modal
        opened={confirmDelete !== null}
        onClose={() => setConfirmDelete(null)}
        title={confirmDelete ? `Remove ${confirmDelete.owner}/${confirmDelete.name}?` : ""}
        centered
        trapFocus
        closeOnEscape
      >
        {confirmDelete && (
          <Stack gap={16}>
            <Text size="sm">
              Soft-deletes this repository registration (If-Match v{confirmDelete.version}) and attempts to remove its upstream webhook.
            </Text>
            <Group justify="flex-end" gap={8} pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton intent="secondary" data-autofocus onClick={() => setConfirmDelete(null)}>Cancel</AppButton>
              <AppButton
                intent="danger"
                loading={p.busy}
                onClick={() => {
                  const target = confirmDelete;
                  setConfirmDelete(null);
                  void p.onDelete(target);
                }}
              >
                Remove repository
              </AppButton>
            </Group>
          </Stack>
        )}
      </Modal>
    </Stack>
  );
}
