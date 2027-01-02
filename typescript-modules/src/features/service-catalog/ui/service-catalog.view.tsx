"use client";

import React, { useState } from "react";
import { Alert, Badge, Code, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import { authHeaders } from "../../../shared/utils.live";
import { word } from "../../../shared/utils.plain";
import { ServiceCatalogController } from "../controller/service-catalog.controller";
import { ServiceDescriptorModel } from "../models/service-catalog.model";
import { ServiceCatalogState } from "../state/service-catalog.state";
import { DomainsPanel } from "./service-catalog.domains.view";

export interface ServiceCatalogViewProps {
  state: ServiceCatalogState;
  controller: ServiceCatalogController;
  token: string;
}

type Lifecycle = "production" | "staging" | "experimental" | "deprecated";
const LIFECYCLES: Lifecycle[] = ["production", "staging", "experimental", "deprecated"];

export function ServiceCatalogViewComponent({ state, controller, token }: ServiceCatalogViewProps) {
  const [newId, setNewId] = useState("");
  const [newName, setNewName] = useState("");
  const [newOwner, setNewOwner] = useState("");
  const [newLifecycle, setNewLifecycle] = useState<Lifecycle>("production");

  const filtered = state.services.filter(s => {
    const matchKeyword = !state.filterKeyword ||
      s.name.toLowerCase().includes(state.filterKeyword.toLowerCase()) ||
      s.id.toLowerCase().includes(state.filterKeyword.toLowerCase());
    const matchLifecycle = state.filterLifecycle === "all" || s.lifecycle === state.filterLifecycle;
    return matchKeyword && matchLifecycle;
  });

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newId.trim() || !newName.trim() || !newOwner.trim()) return;
    const registered = await controller.registerNewService({
      id: newId.trim(),
      tenantId: authHeaders(token)["X-Tenant-ID"] ?? "",
      name: newName.trim(),
      owner: newOwner,
      lifecycle: newLifecycle
    }, token);
    if (!registered) return;
    setNewId("");
    setNewName("");
    setNewOwner("");
  };

  const productionCount = state.services.filter((s) => s.lifecycle === "production").length;
  const activeCount = state.services.filter((s) => s.status === "ACTIVE").length;

  return (
    <Stack gap={16} w="100%">
      <SimpleGrid cols={{ base: 2, lg: 4 }} spacing={8} verticalSpacing={8}>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Total services</Text>
            <Text fz={22} lh={1.15} fw={600} c="var(--text-primary)" className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{state.services.length}</Text>
            <Text fz={11} c="var(--text-secondary)">Registered catalog</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Production</Text>
            <Text fz={22} lh={1.15} fw={600} c="var(--text-primary)" className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{productionCount}</Text>
            <Text fz={11} c="var(--text-secondary)">Live tier services</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Active</Text>
            <Text fz={22} lh={1.15} fw={600} c={activeCount > 0 ? "green" : "var(--text-primary)"} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{activeCount}</Text>
            <Text fz={11} c="var(--text-secondary)">Healthy status</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Matching filter</Text>
            <Text fz={22} lh={1.15} fw={600} c="var(--text-primary)" className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{filtered.length}</Text>
            <Text fz={11} c="var(--text-secondary)">Visible in table</Text>
          </Stack>
        </Paper>
      </SimpleGrid>

      <Paper withBorder p={16} radius="lg" w="100%" bg="var(--bg-surface)">
        <Stack gap={12}>
          <SectionHeader
            title="Services"
            count={filtered.length}
            actions={
              <Group wrap="wrap" gap={8}>
                <AppTextInput isSearch clearable w={{ base: "100%", sm: 320 }} aria-label="Filter services" placeholder="Filter services…" value={state.filterKeyword} onChange={(e) => void controller.setFilter(e.currentTarget.value, state.filterLifecycle)} />
                <AppButton compact intent="secondary" disabled={!token} onClick={() => void controller.fetchCatalog(token)}>Refresh</AppButton>
              </Group>
            }
          />

          {state.isLoading && <TableSkeleton rows={4} columns={6} />}
          {state.hasError && <NoticeAlert notice={{ ok: false, text: state.errorMessage ?? "Unable to load services." }} />}
          {!state.isLoading && !state.hasError && filtered.length === 0 && <Alert variant="light" color="gray">No services to show. Press Refresh, or register one below.</Alert>}

          {!state.isLoading && filtered.length > 0 && (
            <Table.ScrollContainer minWidth={640}>
              <Table>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>Service ID</Table.Th>
                    <Table.Th>Name</Table.Th>
                    <Table.Th>Tenant</Table.Th>
                    <Table.Th>Owner</Table.Th>
                    <Table.Th>Lifecycle</Table.Th>
                    <Table.Th>Status</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {filtered.map((s: ServiceDescriptorModel) => (
                    <Table.Tr key={s.id}>
                      <Table.Td><Code className="tabular-nums">{s.id}</Code></Table.Td>
                      <Table.Td><Text size="sm" fw={500}>{s.name}</Text></Table.Td>
                      <Table.Td><Text size="xs" c="var(--text-secondary)">{s.tenantId}</Text></Table.Td>
                      <Table.Td>{s.owner}</Table.Td>
                      <Table.Td><Badge size="xs" radius="sm" variant="light">{word(s.lifecycle)}</Badge></Table.Td>
                      <Table.Td><Badge size="xs" radius="sm" variant="dot" color={s.status === "ACTIVE" ? "green" : "gray"}>{word(s.status)}</Badge></Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          )}
        </Stack>
      </Paper>

      <Paper withBorder p={16} radius="lg" w="100%" bg="var(--bg-surface)">
        <Stack gap={12}>
          <SectionHeader title="Register a service" />
          <form onSubmit={handleRegister}>
            <Stack gap={10}>
              <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={8} verticalSpacing={8}>
                <AppTextInput clearable label="Service ID" description="Unique slug identifying this service across platform catalogs" required value={newId} onChange={(e) => setNewId(e.currentTarget.value)} />
                <AppTextInput clearable label="Display name" description="Human-readable service name shown in dashboards" required value={newName} onChange={(e) => setNewName(e.currentTarget.value)} />
                <AppTextInput clearable label="Owner email" description="Primary team or owner contact email for this service" type="email" required value={newOwner} onChange={(e) => setNewOwner(e.currentTarget.value)} />
                <AppSelect searchable label="Stage" description="Current operational maturity lifecycle stage" data={LIFECYCLES.map((value) => ({ value, label: word(value) }))} value={newLifecycle} onChange={(v) => setNewLifecycle((v ?? "production") as Lifecycle)} allowDeselect={false} />
              </SimpleGrid>
              <Group justify="space-between" align="center" gap={8} wrap="wrap" pt={10} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                {!token ? <Text size="sm" c="dimmed">Sign in to register.</Text> : <span />}
                <AppButton type="submit" lifecycle={state.isLoading ? "loading" : state.hasError ? "error" : "idle"} disabled={!token}>Register</AppButton>
              </Group>
            </Stack>
          </form>
        </Stack>
      </Paper>

      <DomainsPanel state={state} controller={controller} token={token} />
    </Stack>
  );
}
