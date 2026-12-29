"use client";

import { useEffect, useState } from "react";
import {
  Alert, Badge, Code, Drawer, Fieldset, Grid, Group, Modal, Paper, Skeleton, Stack, Table, Text
} from "@mantine/core";
import { IconBrandGithub, IconEdit, IconKey, IconPlugConnected, IconRefresh } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../../shared/theme/theme";
import { AppButton } from "../../../../shared/ui/action-button";
import { AppSegmentedControl, AppSelect, AppTextInput } from "../../../../shared/ui/inputs";
import { SectionHeader } from "../../../../shared/ui/section-header";
import { newIdempotencyKey } from "../../../../shared/utils.keys";
import {
  actionsFor, applyDetection, EMPTY_CONNECTION_DRAFT, EMPTY_OAUTH_EXCHANGE_DRAFT, hasProblems, providerOf,
  selectProvider, validateConnection, validateConnectionUpdate, validateOAuthExchange
} from "../../controller/source-control-integration.controller";
import {
  ACTION_LABEL, ACTION_WARNING, Connection, ConnectionAction, ConnectionDraft, ConnectionUpdateDraft,
  Detection, GitHubOAuthExchangeDraft, Provider
} from "../../models/source-control-integration.model";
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
    setDraft((d) => ({ ...applyDetection(d, providers, found), name: d.name || found.owner }));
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
        <Stack gap={8}>
          <Stack gap={8}>
            <Grid gutter={8} align="flex-end">
              <Grid.Col span={{ base: 12, sm: 9 }}>
                <AppTextInput
                  clearable
                  label="Repository address (optional)"
                  value={repoUrl}
                  onChange={(e) => setRepoUrl(e.currentTarget.value)}
                />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 3 }}>
                <AppButton
                  type="button"
                  intent="secondary"
                  fullWidth
                  onClick={() => void detect()}
                >
                  Detect
                </AppButton>
              </Grid.Col>
            </Grid>
            <Text size="sm" c="dimmed">Paste a repository URL to pre-fill the provider and host.</Text>
          </Stack>
          {detectNote && (
            <Text size="sm" c="dimmed" role="status">
              {detectNote}
            </Text>
          )}
          <Grid gutter={8} align="flex-start">
            <Grid.Col span={{ base: 12, sm: 6, md: 3 }}>
              <AppTextInput
                clearable
                label="Name"
                required
                error={err("name")}
                value={draft.name}
                onChange={(e) => setDraft({ ...draft, name: e.currentTarget.value })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 6, md: 3 }}>
              <AppSelect
                searchable
                label="Provider"
                required
                error={err("providerType")}
                data={providers.map((p) => ({ value: p.type, label: p.displayName }))}
                value={draft.providerType || null}
                onChange={(v) => setDraft(selectProvider(draft, providers, v ?? ""))}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 6, md: 3 }}>
              <AppSelect
                searchable
                label="Sign-in method"
                required
                error={err("authScheme")}
                disabled={!provider}
                data={(provider?.authSchemes ?? []).map((s) => ({ value: s, label: s }))}
                value={draft.authScheme || null}
                onChange={(v) => setDraft({ ...draft, authScheme: v ?? "" })}
              />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 6, md: 3 }}>
              <AppTextInput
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
              <AppSelect
                label="Credential (stored secret)"
                required
                searchable
                error={err("credentialRef")}
                description={secretPaths.length === 0 ? "No secret is stored yet. Add the provider token under Secrets first; it cannot be typed here." : "Choose a secret from Secrets. The platform never accepts a token here."}
                data={secretPaths.map((s) => ({ value: s, label: s }))}
                value={draft.credentialRef || null}
                onChange={(v) => setDraft({ ...draft, credentialRef: v ?? "" })}
              />
            </Grid.Col>
            {provider?.selfHosted && (
              <Grid.Col span={{ base: 12, sm: 6 }}>
                <AppSelect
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
          <Group justify="flex-end" gap={8}>
            <AppButton type="submit" loading={busy}>Verify and connect</AppButton>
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
    const state = newIdempotencyKey();
    window.sessionStorage.setItem(OAUTH_CSRF_KEY, state);
    setOauthNotice(`Prepared CSRF OAuth state (${state.slice(0, 8)}…).`);
  };

  const openActionModal = (connection: Connection, action: ConnectionAction) => {
    setRevokeConfirmText("");
    setPending({ connection, action });
  };

  return (
    <Stack gap={16} w="100%">
      <Paper withBorder w="100%" p={16} bg="var(--bg-surface-elevated)">
        <Stack gap={16}>
          <SectionHeader
            title="Connect source control provider"
            subtitle="Credentials live exclusively in Secrets; raw tokens are never stored in browser state."
            icon={<IconKey size={15} aria-hidden="true" />}
            actions={
              <AppSegmentedControl
                compact
                value={onboardingMode}
                onChange={(v) => setOnboardingMode(v as "oauth" | "secrets")}
                data={[
                  { value: "secrets", label: "Secrets-Managed" },
                  { value: "oauth", label: "GitHub OAuth" }
                ]}
              />
            }
          />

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
              <Stack gap={8}>
                {oauthNotice && (
                  <Alert role="status" variant="light" color={THEME_STATUS_COLOR.active} icon={<IconBrandGithub size={14} aria-hidden="true" />}>
                    {oauthNotice}
                  </Alert>
                )}
                <Grid gutter={8} align="flex-start">
                  <Grid.Col span={{ base: 12, sm: 6, md: 3 }}>
                    <AppTextInput
                      clearable
                      label="OAuth authorization code"
                      required
                      description="One-time code from the GitHub callback."
                      placeholder="Returned from GitHub OAuth callback"
                      error={oauthShown ? oauthProblems.code : undefined}
                      value={oauthDraft.code}
                      onChange={(e) => setOauthDraft({ ...oauthDraft, code: e.currentTarget.value })}
                    />
                  </Grid.Col>
                  <Grid.Col span={{ base: 12, sm: 6, md: 3 }}>
                    <AppTextInput
                      clearable
                      label="Target secret path"
                      required
                      description="Exchanged token is saved here in Secrets."
                      error={oauthShown ? oauthProblems.secretName : undefined}
                      value={oauthDraft.secretName}
                      onChange={(e) => setOauthDraft({ ...oauthDraft, secretName: e.currentTarget.value })}
                    />
                  </Grid.Col>
                  <Grid.Col span={{ base: 12, sm: 6, md: 3 }}>
                    <AppTextInput
                      clearable
                      label="GitHub API base URL"
                      description="Change only for GitHub Enterprise."
                      placeholder="https://api.github.com"
                      error={oauthShown ? oauthProblems.baseUrl : undefined}
                      value={oauthDraft.baseUrl}
                      onChange={(e) => setOauthDraft({ ...oauthDraft, baseUrl: e.currentTarget.value })}
                    />
                  </Grid.Col>
                  <Grid.Col span={{ base: 12, sm: 6, md: 3 }}>
                    <AppTextInput
                      clearable
                      label="Redirect URI (optional)"
                      description="Must match the OAuth app setting."
                      value={oauthDraft.redirectUri}
                      onChange={(e) => setOauthDraft({ ...oauthDraft, redirectUri: e.currentTarget.value })}
                    />
                  </Grid.Col>
                </Grid>
                <Group justify="flex-end" gap={8}>
                  <AppButton type="button" intent="secondary" onClick={prepareOAuthState}>
                    Generate CSRF state
                  </AppButton>
                  <AppButton type="submit" loading={p.busy} leftSection={<IconKey size={13} aria-hidden="true" />}>
                    Exchange OAuth code
                  </AppButton>
                </Group>
              </Stack>
            </form>
          </Fieldset>
        )}
        </Stack>
      </Paper>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Configured connections"
            count={p.connections.length}
            icon={<IconPlugConnected size={15} aria-hidden="true" />}
          />

        {p.loading && p.connections.length === 0 ? (
          <Stack gap={8}>
            <Skeleton height={34} />
            <Skeleton height={34} />
          </Stack>
        ) : (
          <Table.ScrollContainer minWidth={720}>
            <Table>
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
                      <AppButton intent="ghost" compact px={8} onClick={() => openDrawer(c)}>
                        {c.name}
                      </AppButton>
                    </Table.Td>
                    <Table.Td>{providerOf(p.providers, c.providerType)?.displayName ?? c.providerType}</Table.Td>
                    <Table.Td><Text size="xs" className="mono-id" truncate maw={220}>{c.baseUrl}</Text></Table.Td>
                    <Table.Td><Badge size="xs" variant="outline">{c.authScheme}</Badge></Table.Td>
                    <Table.Td><StateBadge state={c.state} /></Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{fmtDate(c.lastVerifiedAt)}</Table.Td>
                    <Table.Td ta="right">
                      <Group gap={8} justify="flex-end" wrap="nowrap">
                        {actionsFor(c).map((a) => (
                          <AppButton
                            key={a}
                            compact
                            intent={a === "revoke" ? "danger" : "secondary"}
                            onClick={() => openActionModal(c, a)}
                          >
                            {ACTION_LABEL[a]}
                          </AppButton>
                        ))}
                        <AppButton
                          compact
                          intent="secondary"
                          leftSection={<IconEdit size={12} aria-hidden="true" />}
                          onClick={() => openDrawer(c)}
                        >
                          Edit
                        </AppButton>
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
        {!p.connections.length && !p.loading && <Text size="sm" c="dimmed">No connections yet.</Text>}
        {p.hasMore && p.onLoadMore && (
          <AppButton compact intent="secondary" loading={p.loading} onClick={p.onLoadMore}>
            Load more connections
          </AppButton>
        )}
        </Stack>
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
          <Stack gap={16}>
            <Group justify="space-between">
              <StateBadge state={drawerConn.state} />
              <Badge size="xs" variant="outline" className="tabular-nums">v{drawerConn.version}</Badge>
            </Group>
            <Table.ScrollContainer minWidth={380}>
              <Table withTableBorder withColumnBorders>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th w="38%">Property</Table.Th>
                    <Table.Th>Value</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  <Table.Tr><Table.Td c="dimmed" fw={500}>Public ID</Table.Td><Table.Td><Code>{drawerConn.publicId}</Code></Table.Td></Table.Tr>
                  <Table.Tr><Table.Td c="dimmed" fw={500}>Host</Table.Td><Table.Td><Code>{drawerConn.baseUrl}</Code></Table.Td></Table.Tr>
                  <Table.Tr><Table.Td c="dimmed" fw={500}>Auth scheme</Table.Td><Table.Td>{drawerConn.authScheme}</Table.Td></Table.Tr>
                  <Table.Tr><Table.Td c="dimmed" fw={500}>Scopes</Table.Td><Table.Td>{drawerConn.scopes.length ? drawerConn.scopes.join(", ") : "none reported"}</Table.Td></Table.Tr>
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
            {drawerConn.stateReason && (
              <Alert p={16} role="status" color="orange" variant="light">
                {drawerConn.stateReason}
              </Alert>
            )}
            <Group gap={8}>
              <AppButton
                compact
                intent="secondary"
                leftSection={<IconRefresh size={12} aria-hidden="true" />}
                onClick={() => p.onReloadConnection(drawerConn.publicId)}
              >
                Reload latest connection
              </AppButton>
              {actionsFor(drawerConn).map((a) => (
                <AppButton
                  key={a}
                  compact
                  intent={a === "revoke" ? "danger" : "secondary"}
                  onClick={() => openActionModal(drawerConn, a)}
                >
                  {ACTION_LABEL[a]}
                </AppButton>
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
                <Stack gap={16}>
                  <AppTextInput
                    clearable
                    label="Connection name"
                    error={editShown ? editProblems.name : undefined}
                    value={editDraft.name}
                    onChange={(e) => setEditDraft({ ...editDraft, name: e.currentTarget.value })}
                  />
                  <AppSelect
                    label="Rotate credential reference (optional)"
                    searchable
                    clearable
                    error={editShown ? editProblems.credentialRef : undefined}
                    data={p.secretPaths.map((s) => ({ value: s, label: s }))}
                    value={editDraft.credentialRef || null}
                    onChange={(v) => setEditDraft({ ...editDraft, credentialRef: v ?? "" })}
                  />
                  <Group justify="flex-end" gap={8}>
                    <AppButton type="submit" compact loading={p.busy}>Save changes</AppButton>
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
        centered
        trapFocus
        closeOnEscape
      >
        {pending && (
          <Stack gap={16}>
            <Text size="sm">{ACTION_WARNING[pending.action]}</Text>
            {pending.action === "revoke" && (
              <AppTextInput
                label={`Type "${pending.connection.name}" to confirm permanent revocation`}
                required
                data-autofocus
                value={revokeConfirmText}
                onChange={(e) => setRevokeConfirmText(e.currentTarget.value)}
              />
            )}
            <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton intent="secondary" data-autofocus={pending.action !== "revoke" ? true : undefined} onClick={() => setPending(null)}>
                Cancel
              </AppButton>
              <AppButton
                intent={pending.action === "revoke" ? "danger" : "primary"}
                loading={p.busy}
                disabled={pending.action === "revoke" && revokeConfirmText !== pending.connection.name}
                onClick={() => {
                  const target = pending;
                  setPending(null);
                  void p.onAct(target.connection, target.action);
                }}
              >
                {ACTION_LABEL[pending.action]}
              </AppButton>
            </Group>
          </Stack>
        )}
      </Modal>
    </Stack>
  );
}
