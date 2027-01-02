"use client";

import React, { useState } from "react";
import { Alert, Badge, Code, Grid, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { IconLock, IconShieldCheck, IconUserCheck } from "@tabler/icons-react";
import { ProviderSignIn } from "../../../shared/ui/provider-sign-in";
import { AppButton } from "../../../shared/ui/action-button";
import { PersonName, usePeople } from "../../../shared/ui/people";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { RoleBasedAccessControlController } from "../controller/role-based-access-control.controller";
import { RoleBasedAccessControlState } from "../state/role-based-access-control.state";
import { RoleMatrix } from "./role-matrix";
import { AccessRequests } from "./access-requests";
import { GuestExtensions } from "./guest-extensions";

export interface RBACViewProps {
  state: RoleBasedAccessControlState;
  controller: RoleBasedAccessControlController;
}

export function RoleBasedAccessControlViewComponent({ state, controller }: RBACViewProps) {
  const [subjectId, setSubjectId] = useState("");
  const [tenantId, setTenantId] = useState("");
  const [role, setRole] = useState("Developer");

  const [evalResource, setEvalResource] = useState("service-catalog");
  const [evalAction, setEvalAction] = useState("write");

  const people = usePeople(state.token ?? "");

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    await controller.login({
      subjectId,
      tenantId,
      roles: [role]
    });
  };

  const handleEvaluate = async (e: React.FormEvent) => {
    e.preventDefault();
    await controller.evaluateAccess(evalResource, evalAction);
  };

  if (!state.token) {
    return (
      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Sign in"
            icon={<IconLock size={15} aria-hidden="true" />}
            badge={<Badge size="xs" variant="dot" color="gray">Not signed in</Badge>}
          />
          <ProviderSignIn />
          <form onSubmit={handleLogin}>
            <Stack gap={8}>
              <SimpleGrid cols={{ base: 1, md: 3 }} spacing={8} verticalSpacing={8}>
                <AppTextInput clearable label="Subject ID" value={subjectId} onChange={(e) => setSubjectId(e.currentTarget.value)} required />
                <RefInput label="Tenant ID" value={tenantId} onChange={(e) => setTenantId(e.currentTarget.value)} required />
                <AppSelect searchable label="Role" data={["Developer", "PlatformAdmin", "Viewer"]} value={role} onChange={(v) => setRole(v ?? "Developer")} allowDeselect={false} />
              </SimpleGrid>
              <Group justify="flex-end" gap={8}>
                <AppButton type="submit" lifecycle={state.isLoading ? "loading" : state.hasError ? "error" : "idle"}>Issue token</AppButton>
              </Group>
            </Stack>
          </form>
        </Stack>
      </Paper>
    );
  }

  return (
    <Stack gap={16} w="100%">
      <AccessRequests state={state} controller={controller} />
      <GuestExtensions state={state} controller={controller} />
      <RoleMatrix state={state} controller={controller} />

      <Paper withBorder w="100%" p={16} bg="var(--bg-surface-elevated)">
        <Stack gap={16}>
          <SectionHeader
            title="Your identity"
            icon={<IconUserCheck size={15} aria-hidden="true" />}
            badge={<Badge size="xs" variant="dot" color="green">Signed in</Badge>}
          />
          <SimpleGrid cols={{ base: 1, md: 3 }} spacing={8} verticalSpacing={8}>
            <div><Text size="sm" c="dimmed">You</Text><PersonName people={people} subject={state.identity?.subjectId ?? ""} token={state.token} /></div>
            <div><Text size="sm" c="dimmed">Tenant ID</Text><Code className="tabular-nums">{state.identity?.tenantId}</Code></div>
            <div><Text size="sm" c="dimmed">Roles</Text><Group gap={8} wrap="wrap">{state.identity?.roles.map((r) => <Badge key={r} size="xs" variant="light">{r}</Badge>)}</Group></div>
          </SimpleGrid>
        </Stack>
      </Paper>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader title="Check a permission" icon={<IconShieldCheck size={15} aria-hidden="true" />} />
          <form onSubmit={handleEvaluate}>
            <Grid gap={8} align="flex-end">
              <Grid.Col span={{ base: 12, sm: 5 }}>
                <AppSelect searchable label="Resource" description="Platform resource area being checked for authorization" data={[{ value: "service-catalog", label: "Service catalog" }, { value: "infrastructure", label: "Infrastructure" }, { value: "*", label: "Everything" }]} value={evalResource} onChange={(v) => setEvalResource(v ?? "service-catalog")} allowDeselect={false} />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 5 }}>
                <AppSelect searchable label="Action" description="Operation level tested against your assigned roles" data={[{ value: "read", label: "Read" }, { value: "write", label: "Write" }, { value: "admin", label: "Admin" }]} value={evalAction} onChange={(v) => setEvalAction(v ?? "read")} allowDeselect={false} />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 2 }}>
                <AppButton type="submit" fullWidth lifecycle={state.isLoading ? "loading" : "idle"}>Check</AppButton>
              </Grid.Col>
            </Grid>
          </form>
          {state.lastEvaluation && (
            <Alert role="status" color={state.lastEvaluation.granted ? "green" : "red"} title={state.lastEvaluation.granted ? "Granted" : "Denied"}>
              {state.lastEvaluation.reason}
            </Alert>
          )}
        </Stack>
      </Paper>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Temporary access and governance"
            count={state.activeGrants.length}
            icon={<IconLock size={15} aria-hidden="true" />}
            actions={
              <Group wrap="wrap" gap={8}>
                <AppButton
                  compact
                  onClick={() => void controller.requestJITAccess({
                    tenantId: state.identity?.tenantId ?? tenantId,
                    subjectId: state.identity?.subjectId ?? subjectId,
                    targetNamespace: "prod-core",
                    role: "PlatformAdmin",
                    reason: "incident break-glass elevation",
                    durationSeconds: 1800,
                    approverRole: "PlatformAdmin",
                    id: crypto.randomUUID(),
                    idempotencyKey: `jit-${Date.now()}`
                  })}
                >
                  Request temporary grant
                </AppButton>
                <AppButton compact intent="secondary" onClick={() => void controller.validateRoleHierarchy({ PlatformAdmin: ["Developer"], Developer: ["Viewer"] })}>
                  Validate role hierarchy
                </AppButton>
                <AppButton
                  compact
                  intent="secondary"
                  onClick={() => void controller.analyzeLeastPrivilege({
                    roles: { Developer: [{ resource: "service-catalog", action: "read" }] },
                    usage: [],
                    staleHours: 24
                  })}
                >
                  Analyze least privilege
                </AppButton>
              </Group>
            }
          />
          {state.activeGrants.length > 0 ? (
            <Table.ScrollContainer minWidth={500}>
              <Table>
                <Table.Thead>
                  <Table.Tr><Table.Th>Role</Table.Th><Table.Th>Namespace</Table.Th><Table.Th>Status</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {state.activeGrants.map((grant) => (
                    <Table.Tr key={grant.id}>
                      <Table.Td>{grant.role}</Table.Td>
                      <Table.Td><Code>{grant.targetNamespace}</Code></Table.Td>
                      <Table.Td><Badge size="xs" variant="dot" color={grant.status === "ACTIVE" ? "green" : "gray"}>{grant.status}</Badge></Table.Td>
                      <Table.Td ta="right">
                        <AppButton
                          compact
                          intent="ghost"
                          color="red"
                          confirmTitle="Revoke temporary access grant"
                          confirmMessage={`Revoke temporary ${grant.role} access in ${grant.targetNamespace}?`}
                          confirmLabel="Revoke grant"
                          onClick={() => void controller.revokeJITAccess(grant.id)}
                        >
                          Revoke
                        </AppButton>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          ) : (
            <Alert variant="light" color="gray">No active temporary access grants.</Alert>
          )}
          {state.hierarchyValid !== null && <Text size="sm">Role hierarchy: {state.hierarchyValid ? "valid" : "invalid"}</Text>}
          {state.leastPrivilegeReport && <Text size="sm" className="tabular-nums">Least privilege findings: {(state.leastPrivilegeReport.findings ?? []).length}</Text>}
        </Stack>
      </Paper>
    </Stack>
  );
}
