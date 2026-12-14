"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import React, { useState } from "react";
import { Alert, Badge, Button, Code, Group, Paper, Select, SimpleGrid, Stack, Table, Text, TextInput, Title } from "@mantine/core";
import { RoleBasedAccessControlState } from "../state/role-based-access-control.state";
import { RoleBasedAccessControlController } from "../controller/role-based-access-control.controller";

export interface RBACViewProps {
  state: RoleBasedAccessControlState;
  controller: RoleBasedAccessControlController;
}

export function RoleBasedAccessControlViewComponent({ state, controller }: RBACViewProps) {
  const [subjectId, setSubjectId] = useState("developer-sarah");
  const [tenantId, setTenantId] = useState("tenant-fintech");
  const [role, setRole] = useState("Developer");

  const [evalResource, setEvalResource] = useState("service-catalog");
  const [evalAction, setEvalAction] = useState("write");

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
      <Paper withBorder p="md">
        <Group justify="space-between" mb="sm" wrap="wrap" gap="sm">
          <Title order={4}>Sign in</Title>
          <Badge size="xs" variant="dot" color="gray">Not signed in</Badge>
        </Group>
        <form onSubmit={handleLogin}>
          <SimpleGrid cols={{ base: 1, md: 3 }}>
            <TextInput label="Subject ID" value={subjectId} onChange={(e) => setSubjectId(e.currentTarget.value)} required />
            <RefInput label="Tenant ID" value={tenantId} onChange={(e) => setTenantId(e.currentTarget.value)} required />
            <Select label="Role" data={["Developer", "PlatformAdmin", "Viewer"]} value={role} onChange={(v) => setRole(v ?? "Developer")} allowDeselect={false} />
          </SimpleGrid>
          <Button type="submit" mt="md">Issue token</Button>
        </form>
      </Paper>
    );
  }

  return (
    <Stack>
      <Paper withBorder p="md">
        <Group justify="space-between" mb="sm" wrap="wrap" gap="sm">
          <Title order={4}>Your identity</Title>
          <Badge size="xs" variant="dot" color="green">Signed in</Badge>
        </Group>
        <SimpleGrid cols={{ base: 1, md: 3 }}>
          <div><Text size="xs" c="dimmed">Subject ID</Text><Code>{state.identity?.subjectId}</Code></div>
          <div><Text size="xs" c="dimmed">Tenant ID</Text><Code>{state.identity?.tenantId}</Code></div>
          <div><Text size="xs" c="dimmed">Roles</Text><Group gap={4} wrap="wrap">{state.identity?.roles.map((r) => <Badge key={r} size="xs" variant="light">{r}</Badge>)}</Group></div>
        </SimpleGrid>
      </Paper>

      <Paper withBorder p="md">
        <Title order={4} mb="sm">Check a permission</Title>
        <form onSubmit={handleEvaluate}>
          <Group align="flex-end" wrap="wrap" gap="sm">
            <Select w={{ base: "100%", sm: 220 }} label="Resource" data={[{ value: "service-catalog", label: "Service catalog" }, { value: "infrastructure", label: "Infrastructure" }, { value: "*", label: "Everything" }]} value={evalResource} onChange={(v) => setEvalResource(v ?? "service-catalog")} allowDeselect={false} />
            <Select w={{ base: "100%", sm: 180 }} label="Action" data={[{ value: "read", label: "Read" }, { value: "write", label: "Write" }, { value: "admin", label: "Admin" }]} value={evalAction} onChange={(v) => setEvalAction(v ?? "read")} allowDeselect={false} />
            <Button type="submit">Check</Button>
          </Group>
        </form>
        {state.lastEvaluation && (
          <Alert mt="sm" color={state.lastEvaluation.granted ? "green" : "red"} title={state.lastEvaluation.granted ? "Granted" : "Denied"}>
            {state.lastEvaluation.reason}
          </Alert>
        )}
      </Paper>

      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>Temporary access and governance</Title>
          <Group wrap="wrap" gap="xs">
            <Button
              onClick={() => void controller.requestJITAccess({
                tenantId: state.identity?.tenantId ?? tenantId,
                subjectId: state.identity?.subjectId ?? subjectId,
                targetNamespace: "prod-core",
                role: "PlatformAdmin",
                reason: "incident break-glass elevation",
                durationSeconds: 1800,
                approverRole: "PlatformAdmin",
                idempotencyKey: `jit-${Date.now()}`
              })}
            >
              Request temporary grant
            </Button>
            <Button variant="default" onClick={() => void controller.validateRoleHierarchy({ PlatformAdmin: ["Developer"], Developer: ["Viewer"] })}>
              Validate role hierarchy
            </Button>
            <Button
              variant="default"
              onClick={() => void controller.analyzeLeastPrivilege({
                roles: { Developer: [{ resource: "service-catalog", action: "read" }] },
                usage: [],
                staleWindowHours: 24
              })}
            >
              Analyze least privilege
            </Button>
          </Group>
          {state.activeGrants.length > 0 && (
            <Table.ScrollContainer minWidth={500}>
              <Table striped>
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
                        <Button size="compact-xs" variant="subtle" color="red" onClick={() => void controller.revokeJITAccess(grant.id)}>Revoke</Button>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          )}
          {state.hierarchyValid !== null && <Text size="sm">Role hierarchy: {state.hierarchyValid ? "valid" : "invalid"}</Text>}
          {state.leastPrivilegeReport && <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>Least privilege findings: {state.leastPrivilegeReport.findings.length}</Text>}
        </Stack>
      </Paper>
    </Stack>
  );
}
