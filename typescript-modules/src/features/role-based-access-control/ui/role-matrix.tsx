"use client";

import React, { useEffect, useState } from "react";
import { Avatar, Badge, Checkbox, Flex, Group, Modal, Paper, Stack, Table, Text, UnstyledButton } from "@mantine/core";
import { IconCheck, IconChevronDown, IconChevronRight, IconPencil, IconX } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { PeoplePicker, PersonAvatar, PersonName, personName, usePeople, type Person } from "../../../shared/ui/people";
import { AppTextInput } from "../../../shared/ui/inputs";
import { RoleBasedAccessControlController } from "../controller/role-based-access-control.controller";
import { RoleBasedAccessControlState } from "../state/role-based-access-control.state";
import { PermissionEntryModel, RoleModel, groupByArea, matrixStats, roleAllows, togglePermission } from "../models/role-based-access-control.model";
import { NoticeAlert } from "../../../shared/ui/problem-alert";

interface RoleMatrixProps {
  state: RoleBasedAccessControlState;
  controller: RoleBasedAccessControlController;
}

function People({ subjects, people, token }: { subjects: readonly string[]; people: readonly Person[]; token: string }) {
  return (
    <Avatar.Group>
      {subjects.slice(0, 3).map((s) => <PersonAvatar key={s} people={people} subject={s} token={token} />)}
      {subjects.length > 3 && <Avatar size="sm">+{subjects.length - 3}</Avatar>}
    </Avatar.Group>
  );
}

function Meter({ role, entries }: { role: RoleModel; entries: readonly PermissionEntryModel[] }) {
  const held = entries.filter((e) => roleAllows(role, e)).length;
  return (
    <Stack gap={2} align="center">
      <Group gap={3} wrap="nowrap" aria-hidden="true">
        {entries.map((e) => (
          <span key={`${e.resource}:${e.action}`} style={{ width: 6, height: 6, borderRadius: 3, background: "currentColor", opacity: roleAllows(role, e) ? 1 : 0.2 }} />
        ))}
      </Group>
      <Text size="xs" c="dimmed" className="tabular-nums">{held}/{entries.length}</Text>
    </Stack>
  );
}

export function RoleMatrix({ state, controller }: RoleMatrixProps) {
  const [closed, setClosed] = useState<ReadonlySet<string>>(new Set());
  const [selected, setSelected] = useState("");
  const [newName, setNewName] = useState("");
  const [newDescription, setNewDescription] = useState("");
  const [person, setPerson] = useState("");
  const [pending, setPending] = useState<{ role: RoleModel; entry: PermissionEntryModel } | null>(null);

  const token = state.token ?? "";
  const people = usePeople(token);

  useEffect(() => {
    void controller.loadRoleMatrix();
  }, [controller, state.token]);

  const matrix = state.roleMatrix;
  const failure = state.hasError ? <NoticeAlert notice={{ ok: false, text: state.errorMessage ?? "" }} /> : null;
  if (!matrix) return failure;

  const areas = groupByArea(matrix.permissions);
  const stats = matrixStats(matrix);
  const custom = (matrix.roles ?? []).find((r) => r.name === selected && !r.builtIn) ?? (matrix.roles ?? []).find((r) => !r.builtIn) ?? null;
  const tenantId = state.identity?.tenantId ?? "";
  const toggle = (role: RoleModel, entry: PermissionEntryModel) => void controller.saveRole(role, togglePermission(role, entry));
  const shade = (role: RoleModel) => (role.name === custom?.name ? { background: "var(--bg-surface-elevated)" } : undefined);

  return (
    <Paper withBorder w="100%" p={16}>
      <Stack gap={16}>
        <Group justify="space-between" align="flex-start">
          <Stack gap={2}>
            <Text fw={600} component="h2">Roles and permissions</Text>
            <Text size="sm" c="dimmed">What each role can do, area by area. Built-in roles are fixed. Custom roles are yours to edit.</Text>
          </Stack>
          <Paper p={8} bg="var(--bg-surface-elevated)">
            <Group gap={32}>
              {([["People", stats.people], ["Roles", stats.roles], ["Sensitive", stats.sensitive]] as const).map(([label, value]) => (
                <div key={label}><Text size="xs" c="dimmed">{label}</Text><Text fw={600} className="tabular-nums">{value}</Text></div>
              ))}
            </Group>
          </Paper>
        </Group>

        {failure}

        <Flex gap={16} align="flex-start" direction={{ base: "column", lg: "row" }}>
          <Table.ScrollContainer minWidth={600} style={{ flex: 1, width: "100%" }}>
            <Table withRowBorders={false}>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Permission</Table.Th>
                  <Table.Th />
                  {(matrix.roles ?? []).map((role) => (
                    <Table.Th key={role.name} ta="center" style={shade(role)}>
                      <Stack gap={4} align="center">
                        {role.builtIn ? <Text size="sm" fw={600}>{role.displayName}</Text> : (
                          <UnstyledButton onClick={() => setSelected(role.name)} aria-pressed={role.name === custom?.name}>
                            <Group gap={4} wrap="nowrap" justify="center"><IconPencil size={14} aria-hidden="true" /><Text size="sm" fw={600}>{role.displayName}</Text></Group>
                          </UnstyledButton>
                        )}
                        <Text size="xs" c="dimmed" className="tabular-nums">{(matrix.permissions ?? []).filter((p) => roleAllows(role, p)).length} of {(matrix.permissions ?? []).length}</Text>
                        <People subjects={role.holders} people={people} token={token} />
                      </Stack>
                    </Table.Th>
                  ))}
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {areas.map(([area, entries]) => (
                  <React.Fragment key={area}>
                    <Table.Tr>
                      <Table.Th>
                        <UnstyledButton
                          aria-expanded={!closed.has(area)}
                          onClick={() => setClosed((prev) => { const next = new Set(prev); if (!next.delete(area)) next.add(area); return next; })}
                        >
                          <Group gap={8} wrap="nowrap">
                            {closed.has(area) ? <IconChevronRight size={14} aria-hidden="true" /> : <IconChevronDown size={14} aria-hidden="true" />}
                            <Text size="sm" fw={600}>{area}</Text>
                          </Group>
                        </UnstyledButton>
                      </Table.Th>
                      <Table.Td ta="right"><Text size="xs" c="dimmed">{entries.length} {entries.length === 1 ? "action" : "actions"}</Text></Table.Td>
                      {(matrix.roles ?? []).map((role) => <Table.Td key={role.name} style={shade(role)}><Meter role={role} entries={entries} /></Table.Td>)}
                    </Table.Tr>
                    {!closed.has(area) && entries.map((entry) => (
                      <Table.Tr key={`${entry.resource}:${entry.action}`}>
                        <Table.Td pl={32} colSpan={2}>
                          <Text size="sm">{entry.label}</Text>
                          {entry.sensitive && <Text size="xs" c="dimmed">Sensitive</Text>}
                        </Table.Td>
                        {(matrix.roles ?? []).map((role) => {
                          const held = roleAllows(role, entry);
                          return (
                            <Table.Td key={role.name} ta="center" style={shade(role)}>
                              {role.builtIn ? (
                                held ? <IconCheck size={14} aria-label="Allowed" /> : <Text size="sm" c="dimmed" aria-label="Not allowed">-</Text>
                              ) : (
                                <Group justify="center">
                                  <Checkbox
                                    aria-label={`${entry.label} for ${role.displayName}`}
                                    checked={held}
                                    disabled={state.isLoading || (!held && !entry.grantable)}
                                    onChange={() => (entry.sensitive && !held ? setPending({ role, entry }) : toggle(role, entry))}
                                  />
                                </Group>
                              )}
                            </Table.Td>
                          );
                        })}
                      </Table.Tr>
                    ))}
                  </React.Fragment>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>

          <Stack gap={16} w={{ base: "100%", lg: 260 }}>
            {custom && (
              <Paper p={12} bg="var(--bg-surface-elevated)">
                <Stack gap={12}>
                  <Group gap={8}><Text fw={600}>{custom.displayName}</Text><Badge size="xs" color="gray">Custom</Badge></Group>
                  {custom.description && <Text size="sm" c="dimmed">{custom.description}</Text>}
                  <Group gap={8} wrap="nowrap">
                    <People subjects={custom.holders} people={people} token={token} />
                    <Text size="sm" fw={600}>{(custom.holders ?? []).length} {(custom.holders ?? []).length === 1 ? "person" : "people"}</Text>
                  </Group>
                  {(custom.holders ?? []).map((subject) => (
                    <Group key={subject} justify="space-between" wrap="nowrap">
                      <Text size="xs" component="div" truncate><PersonName people={people} subject={subject} token={token} /></Text>
                      <AppButton
                        compact
                        intent="ghost"
                        aria-label={`Remove ${personName(people, subject)} from ${custom.displayName}`}
                        confirmTitle="Remove from role"
                        confirmMessage={`Remove ${personName(people, subject)} from ${custom.displayName}?`}
                        confirmLabel="Remove"
                        onClick={() => void controller.setRoleMember({ tenantId, subjectId: subject, roleName: custom.name }, false)}
                      >
                        <IconX size={14} aria-hidden="true" />
                      </AppButton>
                    </Group>
                  ))}
                  <form onSubmit={(e) => { e.preventDefault(); if (person) void controller.setRoleMember({ tenantId, subjectId: person, roleName: custom.name }, true).then((done) => { if (done) setPerson(""); }); }}>
                    <Group gap={8} align="flex-end" wrap="nowrap">
                      <PeoplePicker token={token} label="Add a person" value={person} onChange={setPerson} required />
                      <AppButton compact type="submit">Add</AppButton>
                    </Group>
                  </form>
                  {areas.map(([area, entries]) => {
                    const held = entries.filter((e) => roleAllows(custom, e)).map((e) => e.label).join(", ");
                    return (
                      <Group key={area} align="flex-start" wrap="nowrap" gap={8}>
                        <Text size="xs" c="dimmed" w={90}>{area}</Text>
                        <Text size="xs" c={held ? undefined : "dimmed"} style={{ flex: 1 }}>{held || "No access"}</Text>
                      </Group>
                    );
                  })}
                  <Text size="xs" c="dimmed">Tick boxes in the {custom.displayName} column to change its access. You can only add permissions you hold.</Text>
                  <AppButton
                    compact
                    intent="ghost"
                    color="red"
                    confirmTitle="Delete role"
                    confirmMessage={`Delete ${custom.displayName}? This is refused while people still hold it.`}
                    confirmLabel="Delete role"
                    onClick={() => void controller.deleteRole(custom)}
                  >
                    Delete role
                  </AppButton>
                </Stack>
              </Paper>
            )}
            <form onSubmit={(e) => { e.preventDefault(); void controller.saveRole(null, { displayName: newName, description: newDescription, permissions: [] }).then((done) => { if (done) { setNewName(""); setNewDescription(""); } }); }}>
              <Stack gap={8}>
                <AppTextInput label="New role name" value={newName} onChange={(e) => setNewName(e.currentTarget.value)} required />
                <AppTextInput label="What it is for" value={newDescription} onChange={(e) => setNewDescription(e.currentTarget.value)} />
                <AppButton compact type="submit">Create role</AppButton>
              </Stack>
            </form>
          </Stack>
        </Flex>
      </Stack>

      <Modal opened={pending !== null} onClose={() => setPending(null)} title="Sensitive permission">
        {pending && (
          <Stack gap={16}>
            <Text size="sm">"{pending.entry.label}" is sensitive. Adding it to {pending.role.displayName} affects {(pending.role.holders ?? []).length} {(pending.role.holders ?? []).length === 1 ? "person" : "people"}.</Text>
            <Group justify="flex-end" gap={8}>
              <AppButton intent="secondary" onClick={() => setPending(null)}>Cancel</AppButton>
              <AppButton onClick={() => { toggle(pending.role, pending.entry); setPending(null); }}>Add permission</AppButton>
            </Group>
          </Stack>
        )}
      </Modal>
    </Paper>
  );
}
