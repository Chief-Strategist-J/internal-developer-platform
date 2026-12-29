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
    if (!newId || !newName || !newOwner) return;
    await controller.registerNewService({
      id: newId,
      tenantId: authHeaders(token)["X-Tenant-ID"] ?? "",
      name: newName,
      owner: newOwner,
      lifecycle: newLifecycle
    }, token);
    setNewId("");
    setNewName("");
    setNewOwner("");
  };

  return (
    <Stack gap={16} w="100%">
      <Paper withBorder p={16} w="100%">
        <Stack gap={8}>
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
                      <Table.Td>{s.name}</Table.Td>
                      <Table.Td>{s.tenantId}</Table.Td>
                      <Table.Td>{s.owner}</Table.Td>
                      <Table.Td><Badge size="xs" variant="light">{word(s.lifecycle)}</Badge></Table.Td>
                      <Table.Td><Badge size="xs" variant="dot" color={s.status === "ACTIVE" ? "green" : "gray"}>{word(s.status)}</Badge></Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          )}
        </Stack>
      </Paper>

      <Paper withBorder p={16} w="100%">
        <Stack gap={8}>
          <SectionHeader title="Register a service" />
          <form onSubmit={handleRegister}>
            <Stack gap={8}>
              <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={8} verticalSpacing={8}>
                <AppTextInput clearable label="Service ID" description="Unique slug identifying this service across platform catalogs" required value={newId} onChange={(e) => setNewId(e.currentTarget.value)} />
                <AppTextInput clearable label="Display name" description="Human-readable service name shown in dashboards" required value={newName} onChange={(e) => setNewName(e.currentTarget.value)} />
                <AppTextInput clearable label="Owner email" description="Primary team or owner contact email for this service" type="email" required value={newOwner} onChange={(e) => setNewOwner(e.currentTarget.value)} />
                <AppSelect searchable label="Stage" description="Current operational maturity lifecycle stage" data={LIFECYCLES.map((value) => ({ value, label: word(value) }))} value={newLifecycle} onChange={(v) => setNewLifecycle((v ?? "production") as Lifecycle)} allowDeselect={false} />
              </SimpleGrid>
              {!token && <Text size="sm" c="dimmed">Sign in to register.</Text>}
              <Group justify="flex-end" align="center" gap={8} wrap="wrap">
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
