"use client";

import React, { useEffect, useState } from "react";
import {
  Alert, Badge, Button, Code, Drawer, Fieldset, Grid, Group, Modal, Paper, SegmentedControl, Select,
  Skeleton, Stack, Table, Text, TextInput
} from "@mantine/core";
import { IconBrandGithub, IconEdit, IconKey, IconPlugConnected, IconRefresh } from "@tabler/icons-react";
import {
  ACTION_LABEL, ACTION_WARNING, Connection, ConnectionAction, ConnectionDraft, ConnectionUpdateDraft,
  Detection, GitHubOAuthExchangeDraft, Provider
} from "../../models/source-control-integration.model";
import {
  actionsFor, applyDetection, EMPTY_CONNECTION_DRAFT, EMPTY_OAUTH_EXCHANGE_DRAFT, hasProblems, providerOf,
  selectProvider, validateConnection, validateConnectionUpdate, validateOAuthExchange
} from "../../controller/source-control-integration.controller";
import { StateBadge } from "./state-badge";

const fmtDate = (v?: string): string => (v ? new Date(v).toLocaleString() : "never");
const OAUTH_CSRF_KEY = "idp-sci-oauth-state";

export interface WizardProps {
  providers: readonly Provider[];
  secretPaths: readonly string[];
  busy?: boolean;
  onDetect: (url: string) => Promise<Detection | null>;
  onSubmit: (draft: ConnectionDraft) => void;
}

export function ConnectionWizard({ providers, secretPaths, busy, onDetect, onSubmit }: WizardProps) {
  const [draft, setDraft] = useState<ConnectionDraft>(EMPTY_CONNECTION_DRAFT);
  const [repoUrl, setRepoUrl] = useState("");
  const [detectNote, setDetectNote] = useState("");
  const [shown, setShown] = useState(false);
  const provider = providers.find((p) => p.type === draft.providerType);
  const problems = validateConnection(draft, providers, secretPaths);
  const err = (k: keyof ConnectionDraft) => (shown ? problems[k] : undefined);

  const detect = async () => {
    const found = repoUrl.trim() ? await onDetect(repoUrl.trim()) : null;
    if (!found) {
      setDetectNote("Could not recognise that address. Choose the provider yourself.");
      return;
    }
    setDraft((d) => applyDetection(d, providers, found));
    setDetectNote(`Detected ${found.owner}/${found.name}.`);
  };

  return (
    <Fieldset legend="Register connection">
      <form
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          setShown(true);
          if (!hasProblems(problems)) onSubmit(draft);
        }}
      >
        <Stack gap="sm">
          <Stack gap={4}>
            <Grid gutter="xs" align="flex-end">
              <Grid.Col span={{ base: 12, sm: 9 }}>
                <TextInput
                  size="xs"
                  w="100%"
                  label="Repository address (optional)"
                  placeholder="https://git.example.com/acme/service"
                  value={repoUrl}
                  onChange={(e) => setRepoUrl(e.currentTarget.value)}
                />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 3 }}>
                <Button
                  type="button"
                  size="xs"
                  variant="default"
                  fullWidth
                  onClick={() => void detect()}
                >
                  Detect
                </Button>
              </Grid.Col>
            </Grid>
            <Text size="xs" c="dimmed">Paste a repository URL to pre-fill the provider and host.</Text>
          </Stack>
          {detectNote && (
            <Text size="xs" c="dimmed" role="status">
              {detectNote}
            </Text>
          )}
          <Grid gutter="sm" align="flex-start">
            <Grid.Col span={{ base: 12, sm: 6 }}>
              <TextInput
                size="xs"
                w="100%"
                label="Name"
                required
                placeholder="corp-git"
                error={err("name")}
                value={draft.name}
                onChange={(e) => setDraft({ ...draft, name: e.currentTarget.value })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 6 }}>
              <Select
                size="xs"
                w="100%"
                label="Provider"
                required
                error={err("providerType")}
                data={providers.map((p) => ({ value: p.type, label: p.displayName }))}
                value={draft.providerType || null}
                onChange={(v) => setDraft(selectProvider(draft, providers, v ?? ""))}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 6 }}>
              <Select
                size="xs"
                w="100%"
                label="Sign-in method"
                required
                error={err("authScheme")}
                disabled={!provider}
                data={(provider?.authSchemes ?? []).map((s) => ({ value: s, label: s }))}
                value={draft.authScheme || null}
                onChange={(v) => setDraft({ ...draft, authScheme: v ?? "" })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 6 }}>
              <TextInput
                size="xs"
                w="100%"
                label="Host address"
                required
                error={err("baseUrl")}
                description={provider?.selfHosted ? "Your own server, for example https://git.example.com." : undefined}
                readOnly={Boolean(provider && !provider.selfHosted)}
                value={draft.baseUrl}
                onChange={(e) => setDraft({ ...draft, baseUrl: e.currentTarget.value })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: provider?.selfHosted ? 6 : 12 }}>
              <Select
                size="xs"
                w="100%"
                label="Credential (stored secret)"
                required
                searchable
                error={err("credentialRef")}
                description="Choose a secret from Secrets. The platform never accepts a token here."
                data={secretPaths.map((s) => ({ value: s, label: s }))}
                value={draft.credentialRef || null}
                onChange={(v) => setDraft({ ...draft, credentialRef: v ?? "" })}
              />
            </Grid.Col>
            {provider?.selfHosted && (
              <Grid.Col span={{ base: 12, sm: 6 }}>
                <Select
                  size="xs"
                  w="100%"
                  label="CA bundle secret (optional)"
                  searchable
                  clearable
                  error={err("caBundleRef")}
                  description="PEM root CA stored in Secrets for self-hosted TLS."
                  data={secretPaths.map((s) => ({ value: s, label: s }))}
                  value={draft.caBundleRef || null}
                  onChange={(v) => setDraft({ ...draft, caBundleRef: v ?? "" })}
                />
              </Grid.Col>
            )}
          </Grid>
          <Group justify="flex-end">
            <Button type="submit" size="xs" loading={busy}>Verify and connect</Button>
          </Group>
        </Stack>
      </form>
    </Fieldset>
  );
}

export interface ConnectionsPanelProps {
  providers: readonly Provider[];
  secretPaths: readonly string[];
  connections: readonly Connection[];
  selectedConn: string;
  busy: boolean;
  loading?: boolean;
  hasMore?: boolean;
  staleConnection?: Connection | null;
  onSelectConn: (connectionId: string) => void;
  onLoadMore?: () => void;
  onReloadConnection: (connectionId: string) => void;
  onDetect: (url: string) => Promise<Detection | null>;
  onCreate: (draft: ConnectionDraft) => Promise<void>;
  onExchangeOAuth: (draft: GitHubOAuthExchangeDraft) => Promise<boolean>;
  onUpdate: (connection: Connection, draft: ConnectionUpdateDraft) => Promise<boolean>;
  onAct: (connection: Connection, action: ConnectionAction) => Promise<boolean>;
}

export function ConnectionsPanel(p: ConnectionsPanelProps) {
  const [onboardingMode, setOnboardingMode] = useState<"oauth" | "secrets">("secrets");
  const [oauthDraft, setOauthDraft] = useState<GitHubOAuthExchangeDraft>(EMPTY_OAUTH_EXCHANGE_DRAFT);
  const [oauthShown, setOauthShown] = useState(false);
  const [oauthNotice, setOauthNotice] = useState("");
  const [drawerConnId, setDrawerConnId] = useState("");
  const [editDraft, setEditDraft] = useState<ConnectionUpdateDraft>({ name: "", credentialRef: "" });
  const [editShown, setEditShown] = useState(false);
  const [pending, setPending] = useState<{ connection: Connection; action: ConnectionAction } | null>(null);
  const [revokeConfirmText, setRevokeConfirmText] = useState("");

  useEffect(() => {
    if (typeof window === "undefined") return;
    const params = new URLSearchParams(window.location.search);
    const code = params.get("code") ?? "";
    const returnedState = params.get("state") ?? "";
    if (!code) return;
    const expectedState = window.sessionStorage.getItem(OAUTH_CSRF_KEY) ?? "";
    window.sessionStorage.removeItem(OAUTH_CSRF_KEY);
    params.delete("code");
    params.delete("state");
    const cleaned = params.toString();
    window.history.replaceState(null, "", `${window.location.pathname}${cleaned ? `?${cleaned}` : ""}${window.location.hash}`);
    if (expectedState && returnedState !== expectedState) {
      setOauthNotice("OAuth CSRF state mismatch detected. Discarded callback code.");
      return;
    }
    setOnboardingMode("oauth");
    setOauthDraft((d) => ({ ...d, code, redirectUri: `${window.location.origin}${window.location.pathname}` }));
    setOauthNotice("Captured OAuth authorization code. Exchange it to store an opaque secret reference.");
  }, []);

  const oauthProblems = validateOAuthExchange(oauthDraft);
  const drawerConn = p.connections.find((c) => c.publicId === drawerConnId) ?? null;
  const editProblems = validateConnectionUpdate(editDraft, p.secretPaths);

  const openDrawer = (c: Connection) => {
    p.onSelectConn(c.publicId);
    setDrawerConnId(c.publicId);
    setEditDraft({ name: c.name, credentialRef: "" });
    setEditShown(false);
  };

  const prepareOAuthState = () => {
    if (typeof window === "undefined") return;
    const state = crypto.randomUUID();
    window.sessionStorage.setItem(OAUTH_CSRF_KEY, state);
    setOauthNotice(`Prepared CSRF OAuth state (${state.slice(0, 8)}…).`);
  };

  const openActionModal = (connection: Connection, action: ConnectionAction) => {
    setRevokeConfirmText("");
    setPending({ connection, action });
  };

  return (
    <Stack gap="md">
      <Paper withBorder p="sm" bg="var(--bg-surface-elevated)">
        <Group justify="space-between" mb="sm" wrap="wrap">
          <div>
            <Text fw={600} size="sm">Connect source control provider</Text>
            <Text size="xs" c="dimmed">Credentials live exclusively in Secrets; raw tokens are never stored in browser state.</Text>
          </div>
          <SegmentedControl
            size="xs"
            value={onboardingMode}
            onChange={(v) => setOnboardingMode(v as "oauth" | "secrets")}
            data={[
              { value: "secrets", label: "Secrets-Managed" },
              { value: "oauth", label: "GitHub OAuth" }
            ]}
          />
        </Group>

        {onboardingMode === "secrets" ? (
          <ConnectionWizard
            providers={p.providers}
            secretPaths={p.secretPaths}
            busy={p.busy}
            onDetect={p.onDetect}
            onSubmit={(draft) => void p.onCreate(draft)}
          />
        ) : (
          <Fieldset legend="GitHub OAuth code exchange">
            <form
              noValidate
              onSubmit={(e) => {
                e.preventDefault();
                setOauthShown(true);
                if (!hasProblems(oauthProblems)) {
                  void p.onExchangeOAuth(oauthDraft).then((ok) => {
                    if (ok) setOauthDraft(EMPTY_OAUTH_EXCHANGE_DRAFT);
                  });
                }
              }}
            >
              <Stack gap="sm">
                {oauthNotice && (
                  <Alert role="status" variant="light" color="olive" icon={<IconBrandGithub size={14} aria-hidden="true" />}>
                    {oauthNotice}
                  </Alert>
                )}
                <Grid gutter="sm" align="flex-start">
                  <Grid.Col span={{ base: 12, sm: 6 }}>
                    <TextInput
                      size="xs"
                      w="100%"
                      label="OAuth authorization code"
                      required
                      placeholder="Returned from GitHub OAuth callback"
                      error={oauthShown ? oauthProblems.code : undefined}
                      value={oauthDraft.code}
                      onChange={(e) => setOauthDraft({ ...oauthDraft, code: e.currentTarget.value })}
                    />
                  </Grid.Col>
                  <Grid.Col span={{ base: 12, sm: 6 }}>
                    <TextInput
                      size="xs"
                      w="100%"
                      label="Target secret path"
                      required
                      description="Exchanged token is saved here in Secrets."
                      error={oauthShown ? oauthProblems.secretName : undefined}
                      value={oauthDraft.secretName}
                      onChange={(e) => setOauthDraft({ ...oauthDraft, secretName: e.currentTarget.value })}
                    />
                  </Grid.Col>
                  <Grid.Col span={{ base: 12, sm: 6 }}>
                    <TextInput
                      size="xs"
                      w="100%"
                      label="GitHub API base URL"
                      placeholder="https://api.github.com"
                      error={oauthShown ? oauthProblems.baseUrl : undefined}
                      value={oauthDraft.baseUrl}
                      onChange={(e) => setOauthDraft({ ...oauthDraft, baseUrl: e.currentTarget.value })}
                    />
                  </Grid.Col>
                  <Grid.Col span={{ base: 12, sm: 6 }}>
                    <TextInput
                      size="xs"
                      w="100%"
                      label="Redirect URI (optional)"
                      placeholder="https://portal.internal/callback"
                      value={oauthDraft.redirectUri}
                      onChange={(e) => setOauthDraft({ ...oauthDraft, redirectUri: e.currentTarget.value })}
                    />
                  </Grid.Col>
                </Grid>
                <Group justify="flex-end" gap="xs">
                  <Button type="button" size="xs" variant="default" onClick={prepareOAuthState}>
                    Generate CSRF state
                  </Button>
                  <Button type="submit" size="xs" loading={p.busy} leftSection={<IconKey size={13} aria-hidden="true" />}>
                    Exchange OAuth code
                  </Button>
                </Group>
              </Stack>
            </form>
          </Fieldset>
        )}
      </Paper>

      <Paper withBorder p="sm">
        <Group justify="space-between" mb="xs">
          <Group gap="xs">
            <IconPlugConnected size={15} aria-hidden="true" />
            <Text fw={600} size="sm">Configured connections ({p.connections.length})</Text>
          </Group>
        </Group>

        {p.loading && p.connections.length === 0 ? (
          <Stack gap="xs">
            <Skeleton height={34} />
            <Skeleton height={34} />
          </Stack>
        ) : (
          <Table.ScrollContainer minWidth={720}>
            <Table striped highlightOnHover>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Name</Table.Th>
                  <Table.Th>Provider</Table.Th>
                  <Table.Th>Host</Table.Th>
                  <Table.Th>Auth</Table.Th>
                  <Table.Th>State</Table.Th>
                  <Table.Th>Verified</Table.Th>
                  <Table.Th ta="right">Actions</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {p.connections.map((c) => (
                  <Table.Tr key={c.publicId}>
                    <Table.Td>
                      <Button variant="subtle" size="compact-xs" px={4} ml={-4} onClick={() => openDrawer(c)}>
                        {c.name}
                      </Button>
                    </Table.Td>
                    <Table.Td>{providerOf(p.providers, c.providerType)?.displayName ?? c.providerType}</Table.Td>
                    <Table.Td><Text size="xs" className="mono-id" truncate maw={220}>{c.baseUrl}</Text></Table.Td>
                    <Table.Td><Badge size="xs" variant="outline">{c.authScheme}</Badge></Table.Td>
                    <Table.Td><StateBadge state={c.state} /></Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{fmtDate(c.lastVerifiedAt)}</Table.Td>
                    <Table.Td>
                      <Group gap="xs" justify="end" wrap="nowrap">
                        {actionsFor(c).map((a) => (
                          <Button
                            key={a}
                            size="compact-xs"
                            variant={a === "revoke" ? "light" : "default"}
                            color={a === "revoke" ? "red" : undefined}
                            onClick={() => openActionModal(c, a)}
                          >
                            {ACTION_LABEL[a]}
                          </Button>
                        ))}
                        <Button
                          size="compact-xs"
                          variant="default"
                          leftSection={<IconEdit size={12} aria-hidden="true" />}
                          onClick={() => openDrawer(c)}
                        >
                          Edit
                        </Button>
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
        {!p.connections.length && !p.loading && <Text size="sm" c="dimmed" mt="xs">No connections yet.</Text>}
        {p.hasMore && p.onLoadMore && (
          <Button size="xs" variant="default" mt="sm" loading={p.loading} onClick={p.onLoadMore}>
            Load more connections
          </Button>
        )}
      </Paper>

      <Drawer
        opened={drawerConn !== null}
        onClose={() => setDrawerConnId("")}
        title={drawerConn ? `Connection: ${drawerConn.name}` : ""}
        position="right"
        size="md"
        trapFocus
        closeOnEscape
      >
        {drawerConn && (
          <Stack gap="sm">
            <Group justify="space-between">
              <StateBadge state={drawerConn.state} />
              <Badge size="xs" variant="outline">v{drawerConn.version}</Badge>
            </Group>
            <Table withTableBorder withColumnBorders>
              <Table.Tbody>
                <Table.Tr><Table.Td w={120}>Public ID</Table.Td><Table.Td><Code>{drawerConn.publicId}</Code></Table.Td></Table.Tr>
                <Table.Tr><Table.Td>Host</Table.Td><Table.Td><Code>{drawerConn.baseUrl}</Code></Table.Td></Table.Tr>
                <Table.Tr><Table.Td>Auth scheme</Table.Td><Table.Td>{drawerConn.authScheme}</Table.Td></Table.Tr>
                <Table.Tr><Table.Td>Scopes</Table.Td><Table.Td>{drawerConn.scopes.length ? drawerConn.scopes.join(", ") : "none reported"}</Table.Td></Table.Tr>
              </Table.Tbody>
            </Table>
            {drawerConn.stateReason && (
              <Alert role="status" color="orange" variant="light">
                {drawerConn.stateReason}
              </Alert>
            )}
            <Group gap="xs">
              <Button
                size="xs"
                variant="default"
                leftSection={<IconRefresh size={12} aria-hidden="true" />}
                onClick={() => p.onReloadConnection(drawerConn.publicId)}
              >
                Reload latest connection
              </Button>
              {actionsFor(drawerConn).map((a) => (
                <Button
                  key={a}
                  size="xs"
                  variant={a === "revoke" ? "light" : "default"}
                  color={a === "revoke" ? "red" : undefined}
                  onClick={() => openActionModal(drawerConn, a)}
                >
                  {ACTION_LABEL[a]}
                </Button>
              ))}
            </Group>
            <Fieldset legend="Update connection (If-Match)">
              <form
                noValidate
                onSubmit={(e) => {
                  e.preventDefault();
                  setEditShown(true);
                  if (!hasProblems(editProblems)) {
                    void p.onUpdate(drawerConn, editDraft).then((ok) => {
                      if (ok) setEditShown(false);
                    });
                  }
                }}
              >
                <Stack gap="sm">
                  <TextInput
                    size="xs"
                    w="100%"
                    label="Connection name"
                    error={editShown ? editProblems.name : undefined}
                    value={editDraft.name}
                    onChange={(e) => setEditDraft({ ...editDraft, name: e.currentTarget.value })}
                  />
                  <Select
                    size="xs"
                    w="100%"
                    label="Rotate credential reference (optional)"
                    searchable
                    clearable
                    error={editShown ? editProblems.credentialRef : undefined}
                    data={p.secretPaths.map((s) => ({ value: s, label: s }))}
                    value={editDraft.credentialRef || null}
                    onChange={(v) => setEditDraft({ ...editDraft, credentialRef: v ?? "" })}
                  />
                  <Group justify="flex-end">
                    <Button type="submit" size="xs" loading={p.busy}>Save changes</Button>
                  </Group>
                </Stack>
              </form>
            </Fieldset>
          </Stack>
        )}
      </Drawer>

      <Modal
        opened={pending !== null}
        onClose={() => setPending(null)}
        title={pending ? `${ACTION_LABEL[pending.action]} ${pending.connection.name}?` : ""}
        trapFocus
        closeOnEscape
      >
        {pending && (
          <Stack gap="sm">
            <Text size="sm">{ACTION_WARNING[pending.action]}</Text>
            {pending.action === "revoke" && (
              <TextInput
                size="xs"
                w="100%"
                label={`Type "${pending.connection.name}" to confirm permanent revocation`}
                required
                data-autofocus
                value={revokeConfirmText}
                onChange={(e) => setRevokeConfirmText(e.currentTarget.value)}
              />
            )}
            <Group justify="flex-end">
              <Button variant="default" size="xs" data-autofocus={pending.action !== "revoke" ? true : undefined} onClick={() => setPending(null)}>
                Cancel
              </Button>
              <Button
                size="xs"
                color={pending.action === "revoke" ? "red" : undefined}
                loading={p.busy}
                disabled={pending.action === "revoke" && revokeConfirmText !== pending.connection.name}
                onClick={() => {
                  const target = pending;
                  setPending(null);
                  void p.onAct(target.connection, target.action);
                }}
              >
                {ACTION_LABEL[pending.action]}
              </Button>
            </Group>
          </Stack>
        )}
      </Modal>
    </Stack>
  );
}
