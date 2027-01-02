"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Code, Group, Paper, SimpleGrid, Stack, Table, Tabs } from "@mantine/core";
import { IconKey, IconRefresh, IconShieldCheck, IconUsers } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSwitch, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import {
  GroupRoleMapping,
  IdentityAuditEvent,
  IdentityIntegrationHttpAdapter,
  IdentityIssuer,
  IdentitySession,
  IdentityUser
} from "../adapter/identity-integration.adapter";
import { CiTrustPanel } from "./ci-trust.panel";
import { MembersPanel } from "./members.view";
import { OffboardingPanel } from "./offboarding.view";
import { OrgDirectoryPanel } from "./org-directory.view";

function IdentityAuditLogCard({
  auditLogs,
  title = "Recent identity audit events",
  limit,
  actions
}: {
  readonly auditLogs: readonly IdentityAuditEvent[];
  readonly title?: string;
  readonly limit?: number;
  readonly actions?: React.ReactNode;
}) {
  const rows = typeof limit === "number" ? auditLogs.slice(0, limit) : auditLogs;
  return (
    <Paper withBorder w="100%" p={16}>
      <Stack gap={16}>
        <SectionHeader title={title} count={auditLogs.length} icon={<IconShieldCheck size={15} aria-hidden="true" />} actions={actions} />
        <Table.ScrollContainer minWidth={680}>
          <Table>
            <Table.Thead><Table.Tr><Table.Th>Event</Table.Th><Table.Th>Actor</Table.Th><Table.Th>Target</Table.Th><Table.Th>Detail</Table.Th><Table.Th>Time</Table.Th></Table.Tr></Table.Thead>
            <Table.Tbody>
              {rows.map((ev) => (
                <Table.Tr key={ev.id}>
                  <Table.Td><Badge size="xs" variant="light">{ev.eventType}</Badge></Table.Td>
                  <Table.Td>{ev.actorId}</Table.Td>
                  <Table.Td><Code>{ev.targetRef}</Code></Table.Td>
                  <Table.Td>{ev.detail}</Table.Td>
                  <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{new Date(ev.createdAt).toLocaleString()}</Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        {!auditLogs.length && <Alert variant="light" color="gray">No identity audit events recorded yet.</Alert>}
      </Stack>
    </Paper>
  );
}

export function IdentityAuditPanel({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new IdentityIntegrationHttpAdapter(baseUrl), [baseUrl]);
  const [auditLogs, setAuditLogs] = useState<readonly IdentityAuditEvent[]>([]);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    if (!token) {
      setAuditLogs([]);
      return;
    }
    setBusy(true);
    const res = await api.listAuditLogs(token);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setAuditLogs(res.data);
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  if (!token) return <SignInRequired title="Sign in to inspect identity audit events" onSignIn={onSignIn} />;

  return (
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      <IdentityAuditLogCard
        auditLogs={auditLogs}
        title="Identity audit events"
        actions={<AppButton intent="secondary" compact leftSection={<IconRefresh size={12} aria-hidden="true" />} loading={busy} onClick={() => void load()}>Refresh</AppButton>}
      />
    </Stack>
  );
}

export function IdentityIntegrationViewComponent({
  token,
  baseUrl,
  onSignIn,
  onOpenAuditTrail
}: {
  token: string;
  baseUrl: string;
  onSignIn: () => void;
  onOpenAuditTrail?: () => void;
}) {
  const api = useMemo(() => new IdentityIntegrationHttpAdapter(baseUrl), [baseUrl]);
  const [issuers, setIssuers] = useState<readonly IdentityIssuer[]>([]);
  const [users, setUsers] = useState<readonly IdentityUser[]>([]);
  const [sessions, setSessions] = useState<readonly IdentitySession[]>([]);
  const [mappings, setMappings] = useState<readonly GroupRoleMapping[]>([]);
  const [auditLogs, setAuditLogs] = useState<readonly IdentityAuditEvent[]>([]);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [issuerUrl, setIssuerUrl] = useState("");
  const [clientId, setClientId] = useState("");
  const [jwksUri, setJwksUri] = useState("");
  const [mfaRequiredProd, setMfaRequiredProd] = useState(true);
  const [externalParty, setExternalParty] = useState(false);

  const [groupId, setGroupId] = useState("");
  const [roleName, setRoleName] = useState("developer");
  const [scope, setScope] = useState("tenant");

  const [exSessionId, setExSessionId] = useState("");
  const [exAgentId, setExAgentId] = useState("");
  const [exDelegate, setExDelegate] = useState("");
  const [exAudience, setExAudience] = useState("");
  const [exTtl, setExTtl] = useState<number>(300);

  const load = useCallback(async () => {
    if (!token) {
      setIssuers([]);
      setUsers([]);
      setSessions([]);
      setMappings([]);
      setAuditLogs([]);
      return;
    }
    const [issRes, usrRes, sesRes, mapRes, audRes] = await Promise.all([
      api.listIssuers(token),
      api.listUsers(token),
      api.listSessions(token),
      api.listGroupMappings(token),
      onOpenAuditTrail ? Promise.resolve(null) : api.listAuditLogs(token)
    ]);
    if (issRes.success) setIssuers(issRes.data);
    if (usrRes.success) setUsers(usrRes.data);
    if (sesRes.success) setSessions(sesRes.data);
    if (mapRes.success) setMappings(mapRes.data);
    if (audRes?.success) setAuditLogs(audRes.data);
    const firstErr = [issRes, usrRes, sesRes, mapRes, ...(audRes ? [audRes] : [])].find((r) => !r.success);
    if (firstErr && !firstErr.success) setNotice({ ok: false, text: firstErr.error.message });
  }, [api, token, onOpenAuditTrail]);

  useEffect(() => {
    void load();
  }, [load]);

  const runAction = async (fn: () => Promise<{ success: boolean; error?: Error }>, done: string) => {
    setBusy(true);
    const res = await fn();
    setBusy(false);
    setNotice(res.success ? { ok: true, text: done } : { ok: false, text: res.error?.message ?? "Request failed" });
    if (res.success) await load();
    return res.success;
  };

  const handleRegisterIssuer = async (e: React.FormEvent) => {
    e.preventDefault();
    const okSaved = await runAction(
      () => api.registerIssuer(token, {
        issuerUrl,
        clientId,
        jwksUri,
        allowedAlgs: ["RS256", "ES256"],
        mfaRequiredProd,
        externalParty
      }),
      "OIDC issuer registered."
    );
    if (okSaved) setClientId("");
  };

  const handleCreateMapping = async (e: React.FormEvent) => {
    e.preventDefault();
    const okSaved = await runAction(
      () => api.createGroupMapping(token, { groupId, roleName, scope }),
      "Group role mapping created."
    );
    if (okSaved) setGroupId("");
  };

  const handleTokenExchange = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.exchangeToken(token, {
      sessionId: exSessionId,
      agentId: exAgentId,
      delegatingSubject: exDelegate,
      targetAudience: exAudience,
      requestedTtlSec: exTtl
    });
    setBusy(false);
    setNotice(res.success
      ? { ok: true, text: `Issued ${res.data.tokenType} token for ${res.data.audience} (expires ${new Date(res.data.expiresAt).toLocaleTimeString()}).` }
      : { ok: false, text: res.error.message });
  };

  if (!token) return <SignInRequired title="Sign in to manage identity integration" onSignIn={onSignIn} />;

  return (
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}

      <Paper withBorder w="100%" p={16} bg="var(--bg-surface-elevated)">
        <SectionHeader
          title="Identity directory & federation"
          icon={<IconUsers size={15} aria-hidden="true" />}
          badge={
            <Group gap={8} wrap="wrap">
              <Badge size="xs" variant="dot" color="olive" className="tabular-nums">Issuers: {issuers.length}</Badge>
              <Badge size="xs" variant="dot" color="green" className="tabular-nums">Users: {users.length}</Badge>
              <Badge size="xs" variant="dot" color="green" className="tabular-nums">Sessions: {sessions.length}</Badge>
              <Badge size="xs" variant="dot" color="gray" className="tabular-nums">Mappings: {mappings.length}</Badge>
            </Group>
          }
          actions={
            <Group gap={8} wrap="wrap">
              {onOpenAuditTrail && (
                <AppButton intent="ghost" compact onClick={onOpenAuditTrail}>View identity audit in Audit trail</AppButton>
              )}
              <AppButton intent="secondary" compact loading={busy} onClick={() => void runAction(() => api.triggerReconciliation(token), "Directory reconciliation completed.")}>Trigger reconciliation</AppButton>
              <AppButton intent="secondary" compact leftSection={<IconRefresh size={12} aria-hidden="true" />} onClick={() => void load()}>Refresh</AppButton>
            </Group>
          }
        />
      </Paper>

      <Tabs w="100%" defaultValue="members">
        <Tabs.List mb={16} className="portal-tabs-list">
          <Tabs.Tab value="members">Members</Tabs.Tab>
          <Tabs.Tab value="org">Org directory</Tabs.Tab>
          <Tabs.Tab value="offboarding">Offboarding</Tabs.Tab>
          <Tabs.Tab value="issuers">Issuers &amp; Mappings</Tabs.Tab>
          <Tabs.Tab value="ci-trust">Repository approvals</Tabs.Tab>
          <Tabs.Tab value="scim">SCIM &amp; WIF</Tabs.Tab>
          {!onOpenAuditTrail && (
            <Tabs.Tab value="audit" rightSection={<Badge size="xs" variant="light" color="gray" className="tabular-nums">{auditLogs.length}</Badge>}>Audit</Tabs.Tab>
          )}
        </Tabs.List>

        <Tabs.Panel value="members">
          <MembersPanel api={api} token={token} />
        </Tabs.Panel>

        <Tabs.Panel value="org">
          <OrgDirectoryPanel api={api} token={token} />
        </Tabs.Panel>

        <Tabs.Panel value="offboarding">
          <OffboardingPanel api={api} token={token} />
        </Tabs.Panel>

        <Tabs.Panel value="issuers">
          <Stack gap={16}>
            <SimpleGrid cols={{ base: 1, md: 2 }} spacing={16} verticalSpacing={16}>
              <Paper withBorder w="100%" p={16} h="100%" style={{ display: "flex", flexDirection: "column" }}>
                <Stack gap={16} style={{ flex: 1 }}>
                  <SectionHeader title="Register OpenID Connect issuer" icon={<IconShieldCheck size={15} aria-hidden="true" />} />
                  <form onSubmit={(e) => void handleRegisterIssuer(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
                    <Stack gap={16} style={{ flex: 1 }}>
                      <AppTextInput clearable label="Issuer URL" type="url" description="Base OpenID Connect discovery address of the identity provider" required value={issuerUrl} onChange={(e) => setIssuerUrl(e.currentTarget.value)} />
                      <AppTextInput clearable label="Client ID" description="OAuth client identifier registered with the provider" required value={clientId} onChange={(e) => setClientId(e.currentTarget.value)} />
                      <AppTextInput clearable label="JSON Web Key Set URI" description="Optional key set endpoint used to verify token signatures" value={jwksUri} onChange={(e) => setJwksUri(e.currentTarget.value)} />
                      <Group justify="space-between" wrap="wrap" gap={8}>
                        <AppSwitch compact label="Multi-factor authentication required in production" description="Require strong authentication claims for production access" checked={mfaRequiredProd} onChange={(e) => setMfaRequiredProd(e.currentTarget.checked)} />
                        <AppSwitch compact label="External party" description="Mark issuer as external to the primary enterprise directory" checked={externalParty} onChange={(e) => setExternalParty(e.currentTarget.checked)} />
                      </Group>
                      <Group justify="flex-end" gap={8} mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}><AppButton type="submit" loading={busy}>Register issuer</AppButton></Group>
                    </Stack>
                  </form>
                </Stack>
              </Paper>

              <Paper withBorder w="100%" p={16} h="100%" style={{ display: "flex", flexDirection: "column" }}>
                <Stack gap={16} style={{ flex: 1 }}>
                  <SectionHeader title="Create group-to-role mapping" icon={<IconUsers size={15} aria-hidden="true" />} />
                  <form onSubmit={(e) => void handleCreateMapping(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
                    <Stack gap={16} style={{ flex: 1 }}>
                      <AppTextInput clearable label="Group ID" description="Directory group identifier matched from identity claims" required value={groupId} onChange={(e) => setGroupId(e.currentTarget.value)} />
                      <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={16} verticalSpacing={16}>
                        <AppTextInput clearable label="Role name" description="Platform role granted to group members" required value={roleName} onChange={(e) => setRoleName(e.currentTarget.value)} />
                        <AppTextInput clearable label="Scope" description="Tenant or namespace boundary for the role grant" required value={scope} onChange={(e) => setScope(e.currentTarget.value)} />
                      </SimpleGrid>
                      <Group justify="flex-end" gap={8} mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}><AppButton type="submit" loading={busy}>Create mapping</AppButton></Group>
                    </Stack>
                  </form>
                </Stack>
              </Paper>
            </SimpleGrid>

            <Paper withBorder w="100%" p={16}>
              <Stack gap={16}>
                <SectionHeader title="OpenID Connect issuers" count={issuers.length} icon={<IconShieldCheck size={15} aria-hidden="true" />} />
                <Table.ScrollContainer minWidth={640}>
                  <Table>
                    <Table.Thead><Table.Tr><Table.Th>Issuer URL</Table.Th><Table.Th>Client ID</Table.Th><Table.Th>Algorithms</Table.Th><Table.Th>Production Multi-Factor Authentication</Table.Th></Table.Tr></Table.Thead>
                    <Table.Tbody>
                      {issuers.map((iss) => (
                        <Table.Tr key={iss.id}>
                          <Table.Td>{iss.issuerUrl}</Table.Td>
                          <Table.Td><Code>{iss.clientId}</Code></Table.Td>
                          <Table.Td>{(iss.allowedAlgs ?? []).join(", ")}</Table.Td>
                          <Table.Td><Badge size="xs" variant="light" color={iss.mfaRequiredProd ? "green" : "gray"}>{iss.mfaRequiredProd ? "Required" : "Optional"}</Badge></Table.Td>
                        </Table.Tr>
                      ))}
                    </Table.Tbody>
                  </Table>
                </Table.ScrollContainer>
                {!issuers.length && <Alert variant="light" color="gray">No OIDC issuers configured yet.</Alert>}
              </Stack>
            </Paper>

            <Paper withBorder w="100%" p={16}>
              <Stack gap={16}>
                <SectionHeader title="Group role mappings" count={mappings.length} icon={<IconUsers size={15} aria-hidden="true" />} />
                <Table.ScrollContainer minWidth={640}>
                  <Table>
                    <Table.Thead><Table.Tr><Table.Th>Group</Table.Th><Table.Th>Role</Table.Th><Table.Th>Scope</Table.Th><Table.Th>Status</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr></Table.Thead>
                    <Table.Tbody>
                      {mappings.map((m) => (
                        <Table.Tr key={m.id}>
                          <Table.Td><Code>{m.groupId}</Code></Table.Td>
                          <Table.Td>{m.roleName}</Table.Td>
                          <Table.Td>{m.scope}</Table.Td>
                          <Table.Td><Badge size="xs" variant="dot" color={m.status === "APPROVED" || m.status === "ACTIVE" ? "green" : "yellow"}>{m.status}</Badge></Table.Td>
                          <Table.Td ta="right">
                            <Group gap={8} justify="flex-end" wrap="nowrap">
                              <AppButton compact intent="secondary" loading={busy} onClick={() => void runAction(() => api.approveGroupMapping(token, m.id, m.version), "Mapping approved.")}>Approve</AppButton>
                              <AppButton
                                compact
                                intent="danger"
                                loading={busy}
                                confirmTitle="Revoke group-to-role mapping"
                                confirmMessage={`Revoke role ${m.roleName} from group ${m.groupId}?`}
                                confirmLabel="Revoke mapping"
                                onClick={() => void runAction(() => api.revokeGroupMapping(token, m.id, m.version), "Mapping revoked.")}
                              >
                                Revoke
                              </AppButton>
                            </Group>
                          </Table.Td>
                        </Table.Tr>
                      ))}
                    </Table.Tbody>
                  </Table>
                </Table.ScrollContainer>
                {!mappings.length && <Alert variant="light" color="gray">No group mappings yet.</Alert>}
              </Stack>
            </Paper>
          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="ci-trust">
          <CiTrustPanel api={api} token={token} baseUrl={baseUrl} />
        </Tabs.Panel>

        <Tabs.Panel value="scim">
          <Stack gap={16}>
            <Paper withBorder w="100%" p={16}>
              <Stack gap={16}>
                <SectionHeader title="System for Cross-domain Identity Management users & active sessions" count={users.length} icon={<IconUsers size={15} aria-hidden="true" />} />
                <Table.ScrollContainer minWidth={640}>
                  <Table>
                    <Table.Thead><Table.Tr><Table.Th>User</Table.Th><Table.Th>Email</Table.Th><Table.Th>Status</Table.Th><Table.Th>Roles</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr></Table.Thead>
                    <Table.Tbody>
                      {users.map((u) => (
                        <Table.Tr key={u.id}>
                          <Table.Td>{u.displayName || u.subject}</Table.Td>
                          <Table.Td>{u.email}</Table.Td>
                          <Table.Td><Badge size="xs" variant="dot" color={u.status === "ACTIVE" ? "green" : u.status === "SUSPENDED" ? "red" : "yellow"}>{u.status}</Badge></Table.Td>
                          <Table.Td>{(u.roles ?? []).join(", ")}</Table.Td>
                          <Table.Td ta="right">
                            {u.status === "PENDING_APPROVAL" && (
                              <AppButton compact intent="secondary" loading={busy} onClick={() => void runAction(() => api.approveUser(token, u.id, u.version), "User approved.")}>Approve</AppButton>
                            )}
                          </Table.Td>
                        </Table.Tr>
                      ))}
                    </Table.Tbody>
                  </Table>
                </Table.ScrollContainer>
                {!users.length && <Alert variant="light" color="gray">No SCIM users provisioned yet.</Alert>}

                <Table.ScrollContainer minWidth={640}>
                  <Table>
                    <Table.Thead><Table.Tr><Table.Th>Session ID</Table.Th><Table.Th>Subject</Table.Th><Table.Th>Authentication Context</Table.Th><Table.Th>Expires</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr></Table.Thead>
                    <Table.Tbody>
                      {sessions.map((s) => (
                        <Table.Tr key={s.id}>
                          <Table.Td><Code className="tabular-nums">{s.id}</Code></Table.Td>
                          <Table.Td>{s.subject}</Table.Td>
                          <Table.Td>{s.acr}</Table.Td>
                          <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{new Date(s.expiresAt).toLocaleString()}</Table.Td>
                          <Table.Td ta="right">
                            {!s.revokedAt && (
                              <Group gap={8} justify="flex-end" wrap="nowrap">
                                <AppButton compact intent="secondary" loading={busy} onClick={() => void runAction(() => api.stepUpMfa(token, s.id, ["hwk", "mfa"]), "Multi-factor authentication step-up recorded.")}>Step-up verification</AppButton>
                                <AppButton
                                  compact
                                  intent="danger"
                                  loading={busy}
                                  confirmTitle="Revoke active session"
                                  confirmMessage={`Revoke session ${s.id} for ${s.subject}? The user will need to authenticate again.`}
                                  confirmLabel="Revoke session"
                                  onClick={() => void runAction(() => api.revokeSession(token, s.id), "Session revoked.")}
                                >
                                  Revoke
                                </AppButton>
                              </Group>
                            )}
                          </Table.Td>
                        </Table.Tr>
                      ))}
                    </Table.Tbody>
                  </Table>
                </Table.ScrollContainer>
                {!sessions.length && <Alert variant="light" color="gray">No active identity sessions.</Alert>}
              </Stack>
            </Paper>

            <Paper withBorder w="100%" p={16}>
              <Stack gap={16}>
                <SectionHeader title="Delegated token exchange (Workload Identity Federation)" icon={<IconKey size={15} aria-hidden="true" />} />
                <form onSubmit={(e) => void handleTokenExchange(e)}>
                  <Stack gap={8}>
                    <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing={8} verticalSpacing={8}>
                      <AppTextInput clearable label="Session ID" description="Active authenticated session authorizing delegation" required value={exSessionId} onChange={(e) => setExSessionId(e.currentTarget.value)} />
                      <AppTextInput clearable label="Agent ID" description="Workload or automation agent receiving the delegated token" required value={exAgentId} onChange={(e) => setExAgentId(e.currentTarget.value)} />
                      <AppTextInput clearable label="Delegating subject" description="Human or service identity delegating authority" required value={exDelegate} onChange={(e) => setExDelegate(e.currentTarget.value)} />
                      <AppTextInput clearable label="Target audience" description="Intended service audience validated by the receiver" required value={exAudience} onChange={(e) => setExAudience(e.currentTarget.value)} />
                      <AppNumberInput showStepper label="Time to Live (seconds)" description="Lifetime of the issued delegated token in seconds" min={30} max={3600} value={exTtl} onChange={(v) => setExTtl(typeof v === "number" ? v : 300)} />
                    </SimpleGrid>
                    <Group justify="flex-end" gap={8}><AppButton type="submit" loading={busy}>Exchange token</AppButton></Group>
                  </Stack>
                </form>
              </Stack>
            </Paper>
          </Stack>
        </Tabs.Panel>

        {!onOpenAuditTrail && (
          <Tabs.Panel value="audit">
            <IdentityAuditLogCard auditLogs={auditLogs} limit={10} />
          </Tabs.Panel>
        )}
      </Tabs>
    </Stack>
  );
}
