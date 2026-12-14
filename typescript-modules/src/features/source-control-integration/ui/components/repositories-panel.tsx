"use client";

import React, { useState } from "react";
import {
  Alert, Badge, Button, Checkbox, Code, Drawer, Grid, Group, Modal, Paper, ScrollArea, Select, Skeleton,
  Stack, Table, TagsInput, Text, TextInput
} from "@mantine/core";
import {
  IconCloudDownload, IconGitCompare, IconKey, IconLock, IconPlus, IconRefresh, IconSearch, IconShieldCheck, IconTrash
} from "@tabler/icons-react";
import {
  Branch, BRANCH_POLICIES, BranchProtection, CompareResult, Connection, Organization, RemoteRepository,
  Repository, RepositoryDraft, STATE_LABEL, SyncRepositoriesDraft
} from "../../models/source-control-integration.model";
import {
  hasProblems, validateCompare, validateRepository
} from "../../controller/source-control-integration.controller";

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
    setRegDraft({ ...regDraft, connectionId: cid, owner: "", name: "", purposes: [] });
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
    <Stack gap="md">
      <Paper withBorder p="sm" bg="var(--bg-surface-elevated)">
        <Grid gutter="xs" align="flex-end">
          <Grid.Col span={{ base: 12, sm: 4, md: 3 }}>
            <TextInput
              size="xs"
              w="100%"
              label="Search repositories"
              leftSection={<IconSearch size={13} aria-hidden="true" />}
              placeholder="owner/repo or serviceRef"
              value={search}
              onChange={(e) => setSearch(e.currentTarget.value)}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 4, md: 3 }}>
            <Select
              size="xs"
              w="100%"
              label="Connection filter"
              clearable
              data={p.connections.map((c) => ({ value: c.publicId, label: c.name }))}
              value={connFilter || null}
              onChange={(v) => setConnFilter(v ?? "")}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 4, md: 2 }}>
            <Select
              size="xs"
              w="100%"
              label="State filter"
              clearable
              data={["ACTIVE", "DEGRADED", "REMOVED"]}
              value={stateFilter || null}
              onChange={(v) => setStateFilter(v ?? "")}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 12, md: 4 }}>
            <Group gap="xs" justify="flex-end" wrap="wrap">
              <Button
                size="xs"
                variant="default"
                leftSection={<IconCloudDownload size={13} aria-hidden="true" />}
                onClick={openSyncDrawer}
              >
                Sync from Org
              </Button>
              <Button
                size="xs"
                leftSection={<IconPlus size={13} aria-hidden="true" />}
                onClick={() => {
                  setRegShown(false);
                  setRegisterOpen(true);
                }}
              >
                Register repository
              </Button>
            </Group>
          </Grid.Col>
        </Grid>
      </Paper>

      <Paper withBorder p="sm">
        {p.loadingRepos && p.repos.length === 0 ? (
          <Stack gap="xs">
            <Skeleton height={34} />
            <Skeleton height={34} />
          </Stack>
        ) : (
          <Table.ScrollContainer minWidth={920}>
            <Table striped highlightOnHover>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Repository</Table.Th>
                  <Table.Th>Service Ref</Table.Th>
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
                        <Text size="xs" fw={600}>{r.owner}/{r.name}</Text>
                      </Table.Td>
                      <Table.Td>{r.serviceRef ? <Code>{r.serviceRef}</Code> : "—"}</Table.Td>
                      <Table.Td><Badge size="xs" variant="light">{r.branchPolicy ?? "pr-only"}</Badge></Table.Td>
                      <Table.Td>
                        <Group gap={4} wrap="wrap">
                          {r.capabilities.length ? r.capabilities.map((cap) => (
                            <Badge key={cap} size="xs" variant="outline">{cap}</Badge>
                          )) : <Text size="xs" c="dimmed">none</Text>}
                        </Group>
                      </Table.Td>
                      <Table.Td>{r.webhookStatus || "active"}</Table.Td>
                      <Table.Td><Badge size="xs" variant="dot" color={stateColor}>{stateLabel}</Badge></Table.Td>
                      <Table.Td>
                        <Group gap="xs" justify="end" wrap="nowrap">
                          <Button size="compact-xs" variant="default" onClick={() => p.onOpenCommits(r)}>
                            Open in Commits
                          </Button>
                          <Button size="compact-xs" variant="default" onClick={() => p.onOpenActions(r)}>
                            Open in Actions
                          </Button>
                          <Button
                            size="compact-xs"
                            variant="default"
                            leftSection={<IconKey size={11} aria-hidden="true" />}
                            onClick={() => setConfirmRotate(r)}
                          >
                            Rotate secret
                          </Button>
                          <Button
                            size="compact-xs"
                            variant="light"
                            color="red"
                            leftSection={<IconTrash size={11} aria-hidden="true" />}
                            onClick={() => setConfirmDelete(r)}
                          >
                            Remove
                          </Button>
                        </Group>
                      </Table.Td>
                    </Table.Tr>
                  );
                })}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
        {!filteredRepos.length && !p.loadingRepos && <Text size="sm" c="dimmed" mt="xs">No repositories match the current filters.</Text>}
        {p.hasMoreRepos && p.onLoadMoreRepos && (
          <Button size="xs" variant="default" mt="sm" loading={p.loadingRepos} onClick={p.onLoadMoreRepos}>
            Load more repositories
          </Button>
        )}
      </Paper>

      {p.selectedRepo && (
        <Grid gutter="md" align="flex-start">
          <Grid.Col span={{ base: 12, lg: 6 }}>
            <Paper withBorder p="sm">
              <Group justify="space-between" mb="xs">
                <Text fw={600} size="sm">Branches for {p.selectedRepo.owner}/{p.selectedRepo.name}</Text>
                <Badge size="xs" variant="light">{p.branches.length} loaded</Badge>
              </Group>
              {p.loadingBranches && !p.branches.length ? (
                <Stack gap="xs"><Skeleton height={28} /><Skeleton height={28} /></Stack>
              ) : (
                <Table.ScrollContainer minWidth={400}>
                  <Table striped highlightOnHover>
                    <Table.Thead>
                      <Table.Tr><Table.Th>Branch</Table.Th><Table.Th>HEAD SHA</Table.Th><Table.Th>Flags</Table.Th></Table.Tr>
                    </Table.Thead>
                    <Table.Tbody>
                      {p.branches.map((b) => (
                        <Table.Tr key={b.name}>
                          <Table.Td>
                            <Button
                              variant={b.name === p.branch ? "light" : "subtle"}
                              size="compact-xs"
                              onClick={() => p.onSelectBranch(b.name)}
                            >
                              {b.name}
                            </Button>
                          </Table.Td>
                          <Table.Td><code>{(b.commitSha ?? b.headSha ?? "").slice(0, 10) || "—"}</code></Table.Td>
                          <Table.Td>
                            <Group gap={4}>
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
                <Button size="xs" variant="default" mt="xs" loading={p.loadingBranches} onClick={p.onLoadMoreBranches}>
                  Load more branches
                </Button>
              )}
            </Paper>
          </Grid.Col>

          <Grid.Col span={{ base: 12, lg: 6 }}>
            <Stack gap="sm">
              <Paper withBorder p="sm">
                <Group gap="xs" mb="xs">
                  <IconShieldCheck size={15} aria-hidden="true" />
                  <Text fw={600} size="sm">Branch protection matrix {p.branch ? `(${p.branch})` : ""}</Text>
                </Group>
                {p.branchDetail && (
                  <Text size="xs" c="dimmed" mb="xs">
                    HEAD: <code>{p.branchDetail.commitSha?.slice(0, 12) || "—"}</code> | Protected: {p.branchDetail.protected ? "Yes" : "No"}
                  </Text>
                )}
                {p.protection ? (
                  <Table withTableBorder withColumnBorders>
                    <Table.Tbody>
                      <Table.Tr><Table.Td>Required approvals</Table.Td><Table.Td className="tabular-nums"><strong>{p.protection.requiredApprovals}</strong></Table.Td></Table.Tr>
                      <Table.Tr><Table.Td>Enforce admins</Table.Td><Table.Td><Badge size="xs" variant="light" color={p.protection.enforceAdmins ? "green" : "gray"}>{p.protection.enforceAdmins ? "Yes" : "No"}</Badge></Table.Td></Table.Tr>
                      <Table.Tr><Table.Td>Require code owner review</Table.Td><Table.Td><Badge size="xs" variant="light" color={p.protection.requireCodeOwnerReview ? "green" : "gray"}>{p.protection.requireCodeOwnerReview ? "Yes" : "No"}</Badge></Table.Td></Table.Tr>
                      <Table.Tr><Table.Td>Allow force pushes</Table.Td><Table.Td><Badge size="xs" variant="light" color={p.protection.allowForcePushes ? "orange" : "green"}>{p.protection.allowForcePushes ? "Allowed" : "Blocked"}</Badge></Table.Td></Table.Tr>
                      <Table.Tr><Table.Td>Allow deletions</Table.Td><Table.Td><Badge size="xs" variant="light" color={p.protection.allowDeletions ? "orange" : "green"}>{p.protection.allowDeletions ? "Allowed" : "Blocked"}</Badge></Table.Td></Table.Tr>
                      <Table.Tr>
                        <Table.Td>Required status checks</Table.Td>
                        <Table.Td>{p.protection.requiredStatusChecks.length ? p.protection.requiredStatusChecks.join(", ") : "None"}</Table.Td>
                      </Table.Tr>
                    </Table.Tbody>
                  </Table>
                ) : (
                  <Alert role="status" variant="light" color="gray">
                    No protection rule configured for this branch.
                  </Alert>
                )}
              </Paper>

              <Paper withBorder p="sm">
                <Group gap="xs" mb="xs">
                  <IconGitCompare size={15} aria-hidden="true" />
                  <Text fw={600} size="sm">Ref compare</Text>
                </Group>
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
                      <Button
                        type="submit"
                        size="xs"
                        variant="default"
                        fullWidth
                        loading={p.loadingCompare}
                      >
                        Compare
                      </Button>
                    </Grid.Col>
                  </Grid>
                </form>
                {p.compareResult && (
                  <Stack gap="xs" mt="sm">
                    <Text size="xs">
                      Status: <strong>{p.compareResult.status}</strong> | Ahead {p.compareResult.aheadBy} / Behind {p.compareResult.behindBy} ({p.compareResult.totalCommits} commits)
                    </Text>
                    {p.compareResult.commits.map((c) => (
                      <Group key={c.sha} justify="space-between" wrap="nowrap">
                        <Button variant="subtle" size="compact-xs" onClick={() => p.onInspectCommit(c.sha)}>
                          <code>{c.sha.slice(0, 8)}</code>
                        </Button>
                        <Text size="xs" truncate style={{ flex: 1 }}>{c.message}</Text>
                      </Group>
                    ))}
                  </Stack>
                )}
              </Paper>
            </Stack>
          </Grid.Col>
        </Grid>
      )}

      <Modal
        opened={registerOpen}
        onClose={() => setRegisterOpen(false)}
        title="Register repository"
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
          <Stack gap="sm">
            <Select
              size="xs"
              w="100%"
              label="Connection"
              required
              error={regShown ? regProblems.connectionId : undefined}
              data={p.connections.map((c) => ({ value: c.publicId, label: `${c.name} (${STATE_LABEL[c.state]})` }))}
              value={regDraft.connectionId || null}
              onChange={(v) => pickRegConn(v ?? "")}
            />
            <Grid gutter="sm" align="flex-start">
              <Grid.Col span={{ base: 12, sm: 6 }}>
                <Select
                  size="xs"
                  w="100%"
                  label="Owner or organization"
                  required
                  searchable
                  error={regShown ? regProblems.owner : undefined}
                  disabled={p.loadingRemote}
                  placeholder={p.loadingRemote ? "Loading..." : undefined}
                  data={remoteOwners}
                  value={regDraft.owner || null}
                  onChange={(v) => setRegDraft({ ...regDraft, owner: v ?? "", name: "" })}
                />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 6 }}>
                <Select
                  size="xs"
                  w="100%"
                  label="Repository name"
                  required
                  searchable
                  error={regShown ? regProblems.name : undefined}
                  disabled={!regDraft.owner}
                  data={remoteNames}
                  value={regDraft.name || null}
                  onChange={(v) => setRegDraft({ ...regDraft, name: v ?? "" })}
                />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 6 }}>
                <TextInput
                  size="xs"
                  w="100%"
                  label="Service ref (optional)"
                  placeholder="catalog/payments-api"
                  value={regDraft.serviceRef ?? ""}
                  onChange={(e) => setRegDraft({ ...regDraft, serviceRef: e.currentTarget.value })}
                />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 6 }}>
                <Select
                  size="xs"
                  w="100%"
                  label="Branch policy"
                  data={BRANCH_POLICIES.map((bp) => ({ value: bp, label: bp }))}
                  value={regDraft.branchPolicy ?? "pr-only"}
                  onChange={(v) => setRegDraft({ ...regDraft, branchPolicy: v ?? "pr-only" })}
                />
              </Grid.Col>
            </Grid>
            <TagsInput
              size="xs"
              w="100%"
              label="Protected branches"
              description="Press Enter after each branch pattern."
              value={[...(regDraft.protectedBranches ?? [])]}
              onChange={(vals) => setRegDraft({ ...regDraft, protectedBranches: vals })}
            />
            <Checkbox.Group
              size="xs"
              label="Purposes"
              required
              error={regShown ? regProblems.purposes : undefined}
              value={[...regDraft.purposes]}
              onChange={(v) => setRegDraft({ ...regDraft, purposes: v })}
            >
              <Group mt="xs">{(activeConn?.scopes ?? []).map((c) => <Checkbox key={c} value={c} label={c} />)}</Group>
            </Checkbox.Group>
            <Group justify="flex-end" gap="xs">
              <Button
                type="button"
                size="xs"
                variant="light"
                disabled={!regDraft.connectionId}
                loading={p.loadingRemote}
                leftSection={<IconRefresh size={12} aria-hidden="true" />}
                onClick={() => p.onLoadRemote(regDraft.connectionId, { hard: true })}
              >
                Rescan GitHub
              </Button>
              <Button type="submit" size="xs" loading={p.busy}>Register</Button>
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
        <Stack gap="sm">
          <Select
            size="xs"
            w="100%"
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
          <Grid gutter="sm" align="flex-start">
            <Grid.Col span={{ base: 12, sm: 6 }}>
              <Select
                size="xs"
                w="100%"
                label="Organization (optional)"
                clearable
                searchable
                disabled={p.loadingOrgs || !syncConnId}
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
              <Select
                size="xs"
                w="100%"
                label="Default branch policy"
                data={BRANCH_POLICIES.map((bp) => ({ value: bp, label: bp }))}
                value={syncDraft.branchPolicy}
                onChange={(v) => setSyncDraft({ ...syncDraft, branchPolicy: v ?? "pr-only" })}
              />
            </Grid.Col>
          </Grid>
          <Checkbox.Group
            size="xs"
            label="Purposes to grant"
            value={[...syncDraft.purposes]}
            onChange={(v) => setSyncDraft({ ...syncDraft, purposes: v })}
          >
            <Group mt="xs">{(syncConn?.scopes ?? ["read", "webhook"]).map((s) => <Checkbox key={s} value={s} label={s} />)}</Group>
          </Checkbox.Group>
          <Text size="xs" fw={600}>Discovered remote repositories ({p.remoteRepos.length})</Text>
          {p.loadingRemote && !p.remoteRepos.length ? (
            <Stack gap="xs"><Skeleton height={28} /><Skeleton height={28} /></Stack>
          ) : (
            <ScrollArea.Autosize mah={320} type="auto">
              <Table.ScrollContainer minWidth={380}>
                <Table striped>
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
            <Button
              size="xs"
              variant="default"
              loading={p.loadingRemote}
              onClick={() => p.onLoadRemote(syncConnId, { org: syncDraft.org, append: true })}
            >
              Load more remote repositories
            </Button>
          )}
          <Group justify="flex-end" gap="xs">
            <Button size="xs" variant="default" onClick={() => setSyncOpen(false)}>
              Cancel
            </Button>
            <Button
              size="xs"
              disabled={!syncConnId}
              loading={p.busy}
              onClick={() => {
                void p.onSyncRepos(syncConnId, syncDraft).then((ok) => {
                  if (ok) setSyncOpen(false);
                });
              }}
            >
              Sync repositories now
            </Button>
          </Group>
        </Stack>
      </Drawer>

      <Modal
        opened={confirmRotate !== null}
        onClose={() => setConfirmRotate(null)}
        title={confirmRotate ? `Rotate webhook secret for ${confirmRotate.owner}/${confirmRotate.name}?` : ""}
        trapFocus
        closeOnEscape
      >
        {confirmRotate && (
          <Stack gap="sm">
            <Text size="sm">
              Generates a new webhook secret in Secrets, updates the provider webhook, and retains the previous secret during the configured overlap window.
            </Text>
            <Group justify="flex-end">
              <Button size="xs" variant="default" data-autofocus onClick={() => setConfirmRotate(null)}>Cancel</Button>
              <Button
                size="xs"
                loading={p.busy}
                onClick={() => {
                  const target = confirmRotate;
                  setConfirmRotate(null);
                  void p.onRotateWebhook(target);
                }}
              >
                Rotate secret
              </Button>
            </Group>
          </Stack>
        )}
      </Modal>

      <Modal
        opened={confirmDelete !== null}
        onClose={() => setConfirmDelete(null)}
        title={confirmDelete ? `Remove ${confirmDelete.owner}/${confirmDelete.name}?` : ""}
        trapFocus
        closeOnEscape
      >
        {confirmDelete && (
          <Stack gap="sm">
            <Text size="sm">
              Soft-deletes this repository registration (If-Match v{confirmDelete.version}) and attempts to remove its upstream webhook.
            </Text>
            <Group justify="flex-end">
              <Button size="xs" variant="default" data-autofocus onClick={() => setConfirmDelete(null)}>Cancel</Button>
              <Button
                size="xs"
                color="red"
                loading={p.busy}
                onClick={() => {
                  const target = confirmDelete;
                  setConfirmDelete(null);
                  void p.onDelete(target);
                }}
              >
                Remove repository
              </Button>
            </Group>
          </Stack>
        )}
      </Modal>
    </Stack>
  );
}
