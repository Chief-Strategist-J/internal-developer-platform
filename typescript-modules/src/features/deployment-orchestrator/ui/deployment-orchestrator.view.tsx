"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import { word } from "../../../shared/utils.plain";
import React, { useState } from "react";
import { Alert, Anchor, Autocomplete, Badge, Button, Code, Group, Modal, NumberInput, Paper, Select, SimpleGrid, Stack, Table, Text, Title } from "@mantine/core";
import { useMasterData } from "../../../shared/master-data";
import { authHeaders } from "../../../shared/utils.live";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";
import { NO_SOURCE, type DeploymentRunModel, type Source } from "../models/deployment-orchestrator.model";

interface DeploymentOrchestratorViewProps {
  state: DeploymentOrchestratorState;
  controller: DeploymentOrchestratorController;
  token: string;
  sourcePicker?: (value: Source, onChange: (next: Source) => void) => React.ReactNode;
}

export function DeploymentOrchestratorViewComponent({ state, controller, token, sourcePicker }: DeploymentOrchestratorViewProps) {
  const { values } = useMasterData();
  const [serviceName, setServiceName] = useState("demo-orders-service");
  const [environment, setEnvironment] = useState("staging");
  const [imageRepo, setImageRepo] = useState("ghcr.io/org/demo-orders-service");
  const [imageDigest, setImageDigest] = useState("sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa");
  const [port, setPort] = useState(8080);
  const [source, setSource] = useState<Source>(NO_SOURCE);
  // Choosing a repository names the service and its image; both stay editable.
  const pickSource = (next: Source) => {
    if (next.name && next.name !== source.name) {
      setServiceName(next.name.toLowerCase());
      setImageRepo(`ghcr.io/${next.owner}/${next.name}`.toLowerCase());
    }
    setSource(next);
  };
  const tenant = authHeaders(token)["X-Tenant-ID"] ?? "default";
  const [again, setAgain] = useState<DeploymentRunModel | null>(null);
  // Rolling back is an ordinary deploy of an earlier image, so it passes the same checks and is audited the same way.
  const redeploy = async (run: DeploymentRunModel) => {
    setAgain(null);
    await controller.triggerDeployment({
      tenant_id: tenant, service_name: run.service_name, namespace: run.namespace, environment: run.environment,
      image_repository: run.image_repository, image_digest: run.image_digest, port: run.port, replicas: run.replicas,
      strategy: run.strategy, wait: true
    }, token);
  };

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
      wait: true,
      ...(source.repositoryId ? { repository_id: source.repositoryId, ref: source.ref, commit_sha: source.commitSha } : {})
    }, token);
  };

  return (
    <Stack>
      <Paper withBorder p="md">
        <Title order={4} mb="sm">Deploy a service</Title>
        <form onSubmit={handleDeploy}>
          <SimpleGrid cols={{ base: 1, md: 2 }}>
            {sourcePicker?.(source, pickSource)}
            <Autocomplete label="Service" data={values.services} value={serviceName} onChange={setServiceName} required />
            <Select label="Environment" data={values.environments.map((value) => ({ value, label: word(value) }))} value={environment} onChange={(v) => setEnvironment(v ?? "")} allowDeselect={false} required />
            <RefInput label="Image repository" value={imageRepo} onChange={(e) => setImageRepo(e.currentTarget.value)} required />
            <RefInput label="Image digest" placeholder="sha256:..." value={imageDigest} onChange={(e) => setImageDigest(e.currentTarget.value)} required />
            <NumberInput label="Port" min={1} max={65535} allowDecimal={false} value={port} onChange={(v) => setPort(Number(v))} required />
          </SimpleGrid>
          <Group mt="md" wrap="wrap" gap="xs">
            <Button type="submit" loading={state.isLoading} disabled={!token}>Deploy service</Button>
            <Button variant="default" disabled={state.isLoading || !token} onClick={() => void controller.fetchRuns(tenant, token)}>Refresh runs</Button>
            {!token && <Text size="xs" c="dimmed">Sign in to deploy.</Text>}
          </Group>
        </form>
      </Paper>

      {state.hasError && state.errorMessage && <Alert color="red">{state.errorMessage}</Alert>}

      {state.activeRun && (
        <Paper withBorder p="md">
          <Group justify="space-between" wrap="wrap" gap="sm" mb="xs">
            <Title order={5}>Active run <Code style={{ fontVariantNumeric: "tabular-nums" }}>{state.activeRun.id}</Code></Title>
            <Badge size="xs" variant="light">{word(state.activeRun.status)}</Badge>
          </Group>
          {state.activeRun.endpoint_url && <Anchor size="sm" href={state.activeRun.endpoint_url} target="_blank" rel="noreferrer">{state.activeRun.endpoint_url}</Anchor>}
          <Table.ScrollContainer minWidth={600}>
            <Table>
              <Table.Thead><Table.Tr><Table.Th>Stage</Table.Th><Table.Th>Status</Table.Th><Table.Th ta="right">Time (ms)</Table.Th><Table.Th>Message</Table.Th></Table.Tr></Table.Thead>
              <Table.Tbody>
                {state.activeRun.stages.map((s, idx) => <Table.Tr key={idx}><Table.Td>{s.stage}</Table.Td><Table.Td><Badge size="xs" variant="light">{s.status}</Badge></Table.Td><Table.Td ta="right" style={{ fontVariantNumeric: "tabular-nums" }}>{s.duration_ms}</Table.Td><Table.Td>{s.message}</Table.Td></Table.Tr>)}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </Paper>
      )}

      <Modal opened={Boolean(again)} onClose={() => setAgain(null)} title="Roll back">
        {again && (
          <Stack>
            <Text size="sm">Deploy {again.service_name} to {again.environment} again with image <Code style={{ fontVariantNumeric: "tabular-nums" }}>{again.image_digest.slice(0, 19)}</Code>? The running version is replaced.</Text>
            <Group justify="flex-end" wrap="wrap" gap="xs"><Button variant="default" onClick={() => setAgain(null)}>Cancel</Button><Button color="red" onClick={() => void redeploy(again)}>Roll back</Button></Group>
          </Stack>
        )}
      </Modal>

      {state.runs.length > 0 && (
        <Paper withBorder p="md">
          <Title order={5} mb="xs">Recent runs ({state.runs.length})</Title>
          <Table.ScrollContainer minWidth={640}>
            <Table>
              <Table.Thead><Table.Tr><Table.Th>Service</Table.Th><Table.Th>Environment</Table.Th><Table.Th>Status</Table.Th><Table.Th>Run</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr></Table.Thead>
              <Table.Tbody>
                {state.runs.map((run) => <Table.Tr key={run.id}><Table.Td>{run.service_name}</Table.Td><Table.Td>{run.environment}</Table.Td><Table.Td><Badge size="xs" variant="light">{word(run.status)}</Badge></Table.Td><Table.Td><Code style={{ fontVariantNumeric: "tabular-nums" }}>{run.id}</Code></Table.Td><Table.Td ta="right">{run.status === "READY" && <Button size="compact-xs" variant="default" disabled={state.isLoading} onClick={() => setAgain(run)}>Deploy this version again</Button>}</Table.Td></Table.Tr>)}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </Paper>
      )}
    </Stack>
  );
}
