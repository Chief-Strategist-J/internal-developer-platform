"use client";

import { word } from "../../../shared/utils.plain";
import React, { useState } from "react";
import { Alert, Anchor, Autocomplete, Badge, Button, Group, NumberInput, Paper, Select, SimpleGrid, Stack, Table, Text, TextInput, Title } from "@mantine/core";
import { useMasterData } from "../../../shared/master-data";
import { authHeaders } from "../../../shared/utils.live";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";

interface DeploymentOrchestratorViewProps {
  state: DeploymentOrchestratorState;
  controller: DeploymentOrchestratorController;
  token: string;
}

export function DeploymentOrchestratorViewComponent({ state, controller, token }: DeploymentOrchestratorViewProps) {
  const { values } = useMasterData();
  const [serviceName, setServiceName] = useState("demo-orders-service");
  const [environment, setEnvironment] = useState("staging");
  const [imageRepo, setImageRepo] = useState("ghcr.io/org/demo-orders-service");
  const [imageDigest, setImageDigest] = useState("sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa");
  const [port, setPort] = useState(8080);
  const tenant = authHeaders(token)["X-Tenant-ID"] ?? "default";

  const handleDeploy = async (e: React.FormEvent) => {
    e.preventDefault();
    await controller.triggerDeployment({
      tenant_id: tenant,
      service_name: serviceName,
      namespace: environment,
      environment,
      image_repository: imageRepo,
      image_digest: imageDigest,
      port,
      replicas: 2,
      strategy: "rolling",
      wait: true
    }, token);
  };

  return (
    <Stack>
      <Paper withBorder p="md">
        <Title order={4} mb="sm">Deploy a service</Title>
        <form onSubmit={handleDeploy}>
          <SimpleGrid cols={{ base: 1, md: 2 }}>
            <Autocomplete label="Service" data={values.services} value={serviceName} onChange={setServiceName} required />
            <Select label="Environment" data={values.environments.map((value) => ({ value, label: word(value) }))} value={environment} onChange={(v) => setEnvironment(v ?? "")} allowDeselect={false} required />
            <TextInput label="Image repository" value={imageRepo} onChange={(e) => setImageRepo(e.currentTarget.value)} required />
            <TextInput label="Image digest" placeholder="sha256:..." value={imageDigest} onChange={(e) => setImageDigest(e.currentTarget.value)} required />
            <NumberInput label="Port" min={1} max={65535} allowDecimal={false} value={port} onChange={(v) => setPort(Number(v))} required />
          </SimpleGrid>
          <Group mt="md">
            <Button type="submit" loading={state.isLoading} disabled={!token}>Deploy service</Button>
            <Button variant="default" disabled={state.isLoading || !token} onClick={() => void controller.fetchRuns(tenant, token)}>Refresh runs</Button>
            {!token && <Text size="xs" c="dimmed">Sign in to deploy.</Text>}
          </Group>
        </form>
      </Paper>

      {state.hasError && state.errorMessage && <Alert color="red">{state.errorMessage}</Alert>}

      {state.activeRun && (
        <Paper withBorder p="md">
          <Group justify="space-between" mb="xs">
            <Title order={5}>Active run {state.activeRun.id}</Title>
            <Badge variant="light">{word(state.activeRun.status)}</Badge>
          </Group>
          {state.activeRun.endpoint_url && <Anchor size="sm" href={state.activeRun.endpoint_url} target="_blank" rel="noreferrer">{state.activeRun.endpoint_url}</Anchor>}
          <Table.ScrollContainer minWidth={600}>
  <Table>
              <Table.Thead><Table.Tr><Table.Th>Stage</Table.Th><Table.Th>Status</Table.Th><Table.Th>Time (ms)</Table.Th><Table.Th>Message</Table.Th></Table.Tr></Table.Thead>
              <Table.Tbody>
                {state.activeRun.stages.map((s, idx) => <Table.Tr key={idx}><Table.Td>{s.stage}</Table.Td><Table.Td>{s.status}</Table.Td><Table.Td>{s.duration_ms}</Table.Td><Table.Td>{s.message}</Table.Td></Table.Tr>)}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </Paper>
      )}

      {state.runs.length > 0 && (
        <Paper withBorder p="md">
          <Title order={5} mb="xs">Recent runs ({state.runs.length})</Title>
          <Table.ScrollContainer minWidth={600}>
  <Table>
              <Table.Thead><Table.Tr><Table.Th>Service</Table.Th><Table.Th>Environment</Table.Th><Table.Th>Status</Table.Th><Table.Th>Run</Table.Th></Table.Tr></Table.Thead>
              <Table.Tbody>
                {state.runs.map((run) => <Table.Tr key={run.id}><Table.Td>{run.service_name}</Table.Td><Table.Td>{run.environment}</Table.Td><Table.Td>{run.status}</Table.Td><Table.Td>{run.id}</Table.Td></Table.Tr>)}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </Paper>
      )}
    </Stack>
  );
}
