"use client";

import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Fieldset, Group, NumberInput, SimpleGrid, Stack, Switch, Table, Text, TextInput } from "@mantine/core";
import {
  GroupRoleMapping,
  IdentityAuditEvent,
  IdentityIntegrationHttpAdapter,
  IdentityIssuer,
  IdentitySession,
  IdentityUser
} from "../adapter/identity-integration.adapter";

export function IdentityIntegrationViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new IdentityIntegrationHttpAdapter(baseUrl), [baseUrl]);
  const [issuers, setIssuers] = useState<readonly IdentityIssuer[]>([]);
  const [users, setUsers] = useState<readonly IdentityUser[]>([]);
  const [sessions, setSessions] = useState<readonly IdentitySession[]>([]);
  const [mappings, setMappings] = useState<readonly GroupRoleMapping[]>([]);
  const [auditLogs, setAuditLogs] = useState<readonly IdentityAuditEvent[]>([]);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [issuerUrl, setIssuerUrl] = useState("https://accounts.google.com");
  const [clientId, setClientId] = useState("");
  const [jwksUri, setJwksUri] = useState("https://www.googleapis.com/oauth2/v3/certs");
  const [mfaRequiredProd, setMfaRequiredProd] = useState(true);
  const [externalParty, setExternalParty] = useState(false);

  const [groupId, setGroupId] = useState("");
  const [roleName, setRoleName] = useState("developer");
  const [scope, setScope] = useState("tenant");

  const [exSessionId, setExSessionId] = useState("");
  const [exAgentId, setExAgentId] = useState("agent-runner");
  const [exDelegate, setExDelegate] = useState("");
  const [exAudience, setExAudience] = useState("api://platform");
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
      api.listAuditLogs(token)
    ]);
    if (issRes.success) setIssuers(issRes.data);
    if (usrRes.success) setUsers(usrRes.data);
    if (sesRes.success) setSessions(sesRes.data);
    if (mapRes.success) setMappings(mapRes.data);
    if (audRes.success) setAuditLogs(audRes.data);
    const firstErr = [issRes, usrRes, sesRes, mapRes, audRes].find((r) => !r.success);
    if (firstErr && !firstErr.success) setNotice({ ok: false, text: firstErr.error.message });
  }, [api, token]);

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
    <Stack>
      {notice && <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>{notice.text}</Alert>}

      <Group justify="space-between">
        <Group gap="xs">
          <Badge variant="dot" color="olive">Issuers: {issuers.length}</Badge>
          <Badge variant="dot" color="green">Users: {users.length}</Badge>
          <Badge variant="dot" color="green">Sessions: {sessions.length}</Badge>
          <Badge variant="dot" color="gray">Mappings: {mappings.length}</Badge>
        </Group>
        <Group gap="xs">
          <Button variant="default" size="xs" loading={busy} onClick={() => void runAction(() => api.triggerReconciliation(token), "Directory reconciliation completed.")}>Trigger reconciliation</Button>
          <Button variant="default" size="xs" onClick={() => void load()}>Refresh</Button>
        </Group>
      </Group>

      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Fieldset legend="Register OIDC issuer">
          <form onSubmit={(e) => void handleRegisterIssuer(e)}>
            <Stack gap="xs">
              <TextInput label="Issuer URL" required value={issuerUrl} onChange={(e) => setIssuerUrl(e.currentTarget.value)} />
              <TextInput label="Client ID" placeholder="idp-portal-client" required value={clientId} onChange={(e) => setClientId(e.currentTarget.value)} />
              <TextInput label="JWKS URI" value={jwksUri} onChange={(e) => setJwksUri(e.currentTarget.value)} />
              <Group justify="space-between">
                <Switch label="MFA required in prod" checked={mfaRequiredProd} onChange={(e) => setMfaRequiredProd(e.currentTarget.checked)} />
                <Switch label="External party" checked={externalParty} onChange={(e) => setExternalParty(e.currentTarget.checked)} />
              </Group>
              <Group justify="end"><Button type="submit" loading={busy}>Register issuer</Button></Group>
            </Stack>
          </form>
        </Fieldset>

        <Fieldset legend="Create group-to-role mapping">
          <form onSubmit={(e) => void handleCreateMapping(e)}>
            <Stack gap="xs">
              <TextInput label="Group ID" placeholder="eng-platform-admins" required value={groupId} onChange={(e) => setGroupId(e.currentTarget.value)} />
              <SimpleGrid cols={2}>
                <TextInput label="Role name" required value={roleName} onChange={(e) => setRoleName(e.currentTarget.value)} />
                <TextInput label="Scope" required value={scope} onChange={(e) => setScope(e.currentTarget.value)} />
              </SimpleGrid>
              <Group justify="end"><Button type="submit" loading={busy}>Create mapping</Button></Group>
            </Stack>
          </form>
        </Fieldset>
      </SimpleGrid>

      <Fieldset legend="OIDC issuers">
        <Table.ScrollContainer minWidth={600}>
  <Table striped>
            <Table.Thead><Table.Tr><Table.Th>Issuer URL</Table.Th><Table.Th>Client ID</Table.Th><Table.Th>Algs</Table.Th><Table.Th>Prod MFA</Table.Th></Table.Tr></Table.Thead>
            <Table.Tbody>
              {issuers.map((iss) => (
                <Table.Tr key={iss.id}>
                  <Table.Td>{iss.issuerUrl}</Table.Td>
                  <Table.Td>{iss.clientId}</Table.Td>
                  <Table.Td>{iss.allowedAlgs.join(", ")}</Table.Td>
                  <Table.Td><Badge color={iss.mfaRequiredProd ? "green" : "gray"}>{iss.mfaRequiredProd ? "Required" : "Optional"}</Badge></Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        {!issuers.length && <Text size="sm" c="dimmed">No OIDC issuers configured yet.</Text>}
      </Fieldset>

      <Fieldset legend="Group role mappings">
        <Table.ScrollContainer minWidth={600}>
  <Table striped>
            <Table.Thead><Table.Tr><Table.Th>Group</Table.Th><Table.Th>Role</Table.Th><Table.Th>Scope</Table.Th><Table.Th>Status</Table.Th><Table.Th /></Table.Tr></Table.Thead>
            <Table.Tbody>
              {mappings.map((m) => (
                <Table.Tr key={m.id}>
                  <Table.Td>{m.groupId}</Table.Td>
                  <Table.Td>{m.roleName}</Table.Td>
                  <Table.Td>{m.scope}</Table.Td>
                  <Table.Td><Badge color={m.status === "APPROVED" || m.status === "ACTIVE" ? "green" : "yellow"}>{m.status}</Badge></Table.Td>
                  <Table.Td>
                    <Group gap="xs" justify="end">
                      <Button size="compact-xs" variant="default" loading={busy} onClick={() => void runAction(() => api.approveGroupMapping(token, m.id, m.version), "Mapping approved.")}>Approve</Button>
                      <Button size="compact-xs" variant="light" color="red" loading={busy} onClick={() => void runAction(() => api.revokeGroupMapping(token, m.id, m.version), "Mapping revoked.")}>Revoke</Button>
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        {!mappings.length && <Text size="sm" c="dimmed">No group mappings yet.</Text>}
      </Fieldset>

      <Fieldset legend="SCIM users & active sessions">
        <Stack gap="sm">
          <Table.ScrollContainer minWidth={600}>
  <Table striped>
              <Table.Thead><Table.Tr><Table.Th>User</Table.Th><Table.Th>Email</Table.Th><Table.Th>Status</Table.Th><Table.Th>Roles</Table.Th><Table.Th /></Table.Tr></Table.Thead>
              <Table.Tbody>
                {users.map((u) => (
                  <Table.Tr key={u.id}>
                    <Table.Td>{u.displayName || u.subject}</Table.Td>
                    <Table.Td>{u.email}</Table.Td>
                    <Table.Td><Badge color={u.status === "ACTIVE" ? "green" : u.status === "SUSPENDED" ? "red" : "yellow"}>{u.status}</Badge></Table.Td>
                    <Table.Td>{u.roles.join(", ")}</Table.Td>
                    <Table.Td>
                      {u.status === "PENDING_APPROVAL" && (
                        <Button size="compact-xs" variant="default" loading={busy} onClick={() => void runAction(() => api.approveUser(token, u.id, u.version), "User approved.")}>Approve</Button>
                      )}
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!users.length && <Text size="sm" c="dimmed">No SCIM users provisioned yet.</Text>}

          <Table.ScrollContainer minWidth={600}>
  <Table striped>
              <Table.Thead><Table.Tr><Table.Th>Session ID</Table.Th><Table.Th>Subject</Table.Th><Table.Th>ACR</Table.Th><Table.Th>Expires</Table.Th><Table.Th /></Table.Tr></Table.Thead>
              <Table.Tbody>
                {sessions.map((s) => (
                  <Table.Tr key={s.id}>
                    <Table.Td>{s.id}</Table.Td>
                    <Table.Td>{s.subject}</Table.Td>
                    <Table.Td>{s.acr}</Table.Td>
                    <Table.Td>{new Date(s.expiresAt).toLocaleString()}</Table.Td>
                    <Table.Td>
                      {!s.revokedAt && (
                        <Group gap="xs" justify="end">
                          <Button size="compact-xs" variant="default" loading={busy} onClick={() => void runAction(() => api.stepUpMfa(token, s.id, ["hwk", "mfa"]), "MFA step-up recorded.")}>Step-up MFA</Button>
                          <Button size="compact-xs" variant="light" color="red" loading={busy} onClick={() => void runAction(() => api.revokeSession(token, s.id), "Session revoked.")}>Revoke</Button>
                        </Group>
                      )}
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!sessions.length && <Text size="sm" c="dimmed">No active identity sessions.</Text>}
        </Stack>
      </Fieldset>

      <Fieldset legend="Delegated token exchange (WIF)">
        <form onSubmit={(e) => void handleTokenExchange(e)}>
          <SimpleGrid cols={{ base: 1, sm: 5 }}>
            <TextInput label="Session ID" required value={exSessionId} onChange={(e) => setExSessionId(e.currentTarget.value)} />
            <TextInput label="Agent ID" required value={exAgentId} onChange={(e) => setExAgentId(e.currentTarget.value)} />
            <TextInput label="Delegating subject" required value={exDelegate} onChange={(e) => setExDelegate(e.currentTarget.value)} />
            <TextInput label="Target audience" required value={exAudience} onChange={(e) => setExAudience(e.currentTarget.value)} />
            <NumberInput label="TTL (s)" min={30} max={3600} value={exTtl} onChange={(v) => setExTtl(typeof v === "number" ? v : 300)} />
          </SimpleGrid>
          <Group justify="end" mt="xs"><Button type="submit" loading={busy}>Exchange token</Button></Group>
        </form>
      </Fieldset>

      <Fieldset legend={`Recent identity audit events (${auditLogs.length})`}>
        <Table.ScrollContainer minWidth={600}>
  <Table striped>
            <Table.Thead><Table.Tr><Table.Th>Event</Table.Th><Table.Th>Actor</Table.Th><Table.Th>Target</Table.Th><Table.Th>Detail</Table.Th><Table.Th>Time</Table.Th></Table.Tr></Table.Thead>
            <Table.Tbody>
              {auditLogs.slice(0, 10).map((ev) => (
                <Table.Tr key={ev.id}>
                  <Table.Td><Badge variant="light">{ev.eventType}</Badge></Table.Td>
                  <Table.Td>{ev.actorId}</Table.Td>
                  <Table.Td>{ev.targetRef}</Table.Td>
                  <Table.Td>{ev.detail}</Table.Td>
                  <Table.Td>{new Date(ev.createdAt).toLocaleString()}</Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        {!auditLogs.length && <Text size="sm" c="dimmed">No identity audit events recorded yet.</Text>}
      </Fieldset>
    </Stack>
  );
}
