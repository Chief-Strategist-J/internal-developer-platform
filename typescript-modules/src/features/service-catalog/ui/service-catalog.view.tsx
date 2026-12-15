"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import { word } from "../../../shared/utils.plain";
import React, { useState } from "react";
import { Alert, Badge, Button, Code, Group, Loader, Paper, Select, SimpleGrid, Stack, Table, Text, TextInput, Title } from "@mantine/core";
import { authHeaders } from "../../../shared/utils.live";
import { ServiceCatalogState } from "../state/service-catalog.state";
import { ServiceCatalogController } from "../controller/service-catalog.controller";
import { ServiceDescriptorModel } from "../models/service-catalog.model";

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
    <Stack>
      <Paper withBorder p="md">
        <Group justify="space-between" mb="sm" wrap="wrap" gap="sm">
          <Title order={4}>Services</Title>
          <Group wrap="wrap" gap="xs">
            <TextInput w={{ base: "100%", sm: 220 }} aria-label="Filter services" placeholder="Filter services…" value={state.filterKeyword} onChange={(e) => void controller.setFilter(e.currentTarget.value, state.filterLifecycle)} />
            <Button variant="default" disabled={!token} onClick={() => void controller.fetchCatalog(token)}>Refresh</Button>
          </Group>
        </Group>

        {state.isLoading && <Loader size="sm" aria-label="Loading services" />}
        {state.hasError && <Alert color="red">{state.errorMessage}</Alert>}
        {!state.isLoading && !state.hasError && filtered.length === 0 && <Alert variant="light" color="gray">No services to show. Press Refresh, or register one below.</Alert>}

        {!state.isLoading && filtered.length > 0 && (
          <Table.ScrollContainer minWidth={640}>
            <Table>
              <Table.Thead><Table.Tr><Table.Th>Service ID</Table.Th><Table.Th>Name</Table.Th><Table.Th>Tenant</Table.Th><Table.Th>Owner</Table.Th><Table.Th>Lifecycle</Table.Th><Table.Th>Status</Table.Th></Table.Tr></Table.Thead>
              <Table.Tbody>
                {filtered.map((s: ServiceDescriptorModel) => (
                  <Table.Tr key={s.id}>
                    <Table.Td><Code>{s.id}</Code></Table.Td><Table.Td>{s.name}</Table.Td><Table.Td>{s.tenantId}</Table.Td><Table.Td>{s.owner}</Table.Td>
                    <Table.Td><Badge size="xs" variant="light">{word(s.lifecycle)}</Badge></Table.Td><Table.Td><Badge size="xs" variant="dot" color={s.status === "ACTIVE" ? "green" : "gray"}>{word(s.status)}</Badge></Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
      </Paper>

      <Paper withBorder p="md">
        <Title order={4} mb="sm">Register a service</Title>
        <form onSubmit={handleRegister}>
          <SimpleGrid cols={{ base: 1, md: 2 }}>
            <RefInput label="Service ID" placeholder="my-service" required value={newId} onChange={(e) => setNewId(e.currentTarget.value)} />
            <TextInput label="Display name" required value={newName} onChange={(e) => setNewName(e.currentTarget.value)} />
            <TextInput label="Owner email" type="email" required value={newOwner} onChange={(e) => setNewOwner(e.currentTarget.value)} />
            <Select label="Stage" data={LIFECYCLES.map((value) => ({ value, label: word(value) }))} value={newLifecycle} onChange={(v) => setNewLifecycle((v ?? "production") as Lifecycle)} allowDeselect={false} />
          </SimpleGrid>
          <Group mt="md">
            <Button type="submit" disabled={!token}>Register</Button>
            {!token && <Text size="xs" c="dimmed">Sign in to register.</Text>}
          </Group>
        </form>
      </Paper>
    </Stack>
  );
}
