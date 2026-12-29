"use client";

/**
 * Routing settings views: app traffic policy and the cluster's delivery settings.
 */
import { useState } from "react";
import { Alert, Button, Card, Code, Group, Table, TextInput, Title } from "@mantine/core";
import type { Result } from "../../../shared/client-kernel/index";
import { ROUTING_ENDPOINTS as E } from "../../../shared/constants/routing.constants";
import type { RoutingController } from "../controller/routing.controller";
import { BALANCING_FIELDS, BREAKER_FIELDS, DELIVERY_FIELDS, HOST_FIELDS, PLATFORM_FIELDS, POLICY_FIELDS, RETRY_FIELDS, TIMEOUT_FIELDS, toDraft, type Draft, type Field } from "../models/routing.model";
import { RoutingDetail, useRoutingRead } from "./routing.data.view";
import { RoutingFormDialog, type FormRequest } from "./routing.form.view";
import { AppButton } from "../../../shared/ui/action-button";
import { RefInput } from "../../../shared/ui/ref-input";

type Props = Readonly<{ controller: RoutingController; clusterId: string; token: string }>;
type Versioned = Draft & { version: number };

const SECTIONS: readonly (readonly [string, string, readonly Field[], string])[] = [
  ["Set timeout", E.appTrafficTimeouts, TIMEOUT_FIELDS, ""],
  ["Set retries", E.appTrafficRetries, RETRY_FIELDS, "retries"],
  ["Set load balancing", E.appTrafficLoadBalancing, BALANCING_FIELDS, ""],
  ["Set circuit breaker", E.appTrafficCircuitBreaker, BREAKER_FIELDS, "circuitBreaker"]
];

const message = (outcome: Result<unknown, Error>) => (outcome.success ? "" : outcome.error.message);

function Policy({ controller, clusterId, token, appId, environment }: Props & Readonly<{ appId: string; environment: string }>) {
  const query = { environment };
  const { result, reload } = useRoutingRead(() => controller.read(E.appTrafficPolicy, { appId }, token, query), `policy:${appId}:${environment}`);
  const [form, setForm] = useState<FormRequest | null>(null);
  const [history, setHistory] = useState<unknown>(null);
  const policy = result?.success ? (result.data as Versioned) : null;
  const put = (title: string, path: string, fields: readonly Field[], initial: Draft) => setForm({
    title, fields, initial: toDraft(fields, initial),
    submit: async (body) => {
      const outcome = await controller.change({ method: "PUT", path, ids: { appId }, version: policy?.version ?? 0, body, query }, token);
      reload();
      return message(outcome);
    }
  });
  const showHistory = () => void controller.read(E.appTrafficHistory, { appId }, token, query).then((r) => setHistory(r.success ? r.data : r.error.message));
  return (
    <>
      {result && !result.success && <Alert>{result.error.message}</Alert>}
      {policy && <Code block>{JSON.stringify(policy, null, 2)}</Code>}
      <Group my="sm" gap="xs">
        <Button disabled={!result} onClick={() => put("Traffic policy", E.appTrafficPolicy, POLICY_FIELDS, policy ?? { clusterId })}>{policy ? "Replace policy" : "Create policy"}</Button>
        {policy && SECTIONS.map(([title, path, fields, key]) => <Button key={title} variant="light" onClick={() => put(title, path, fields, key ? ((policy[key] as Draft) ?? {}) : policy)}>{title}</Button>)}
        {policy && <Button variant="subtle" onClick={showHistory}>History</Button>}
      </Group>
      {form && <RoutingFormDialog request={form} onClose={() => setForm(null)} />}
      {history !== null && <RoutingDetail title="Policy history" data={history} onClose={() => setHistory(null)} />}
    </>
  );
}

export function RoutingPolicy(props: Props) {
  const [appId, setAppId] = useState("");
  const [environment, setEnvironment] = useState("");
  const [target, setTarget] = useState<{ appId: string; environment: string } | null>(null);
  return (
    <>
      <Group my="sm" align="flex-end">
        <RefInput label="Application ID" value={appId} onChange={(e) => setAppId(e.currentTarget.value.trim())} />
        <TextInput label="Environment" value={environment} onChange={(e) => setEnvironment(e.currentTarget.value.trim())} />
        <Button disabled={!appId || !environment} onClick={() => setTarget({ appId, environment })}>Load policy</Button>
      </Group>
      {target && <Policy key={`${target.appId}:${target.environment}`} {...props} {...target} />}
    </>
  );
}

export function RoutingDelivery({ controller, clusterId, token }: Props) {
  const { result, reload } = useRoutingRead(() => controller.read(E.deliverySettings, { clusterId }, token), `delivery:${clusterId}`);
  const [form, setForm] = useState<FormRequest | null>(null);
  const current = result?.success ? (result.data as Versioned) : null;
  const edit = () => setForm({
    title: "Delivery settings", fields: DELIVERY_FIELDS, initial: current!.version ? toDraft(DELIVERY_FIELDS, current!) : {},
    submit: async (body) => {
      const outcome = await controller.change({ method: "PUT", path: E.deliverySettings, ids: { clusterId }, version: current!.version, body }, token);
      reload();
      return message(outcome);
    }
  });
  return (
    <>
      <Alert my="sm">Only a platform administrator can save these. Changes cannot be planned until they are set.</Alert>
      {result && !result.success && <Alert role="alert" color="red">{result.error.message}</Alert>}
      {current && current.version > 0 && <Code block>{JSON.stringify(current, null, 2)}</Code>}
      <Button my="sm" disabled={!current} onClick={edit}>Edit delivery settings</Button>
      {form && <RoutingFormDialog request={form} onClose={() => setForm(null)} />}
    </>
  );
}

type PlatformProps = Omit<Props, "clusterId">;

function GitHosts({ controller, token }: PlatformProps) {
  const { result, reload } = useRoutingRead(() => controller.read(E.gitHosts, {}, token), "git-hosts");
  const [form, setForm] = useState<FormRequest | null>(null);
  const [error, setError] = useState("");
  const done = (outcome: Result<unknown, Error>) => { setError(message(outcome)); reload(); return message(outcome); };
  const add = () => setForm({ title: "Allow a Git host", fields: HOST_FIELDS, initial: {}, submit: async (body) => done(await controller.create(E.gitHosts, {}, token, body)) });
  const hosts = result?.success ? (result.data as { host: string; createdBy: string }[]) : [];
  return (
    <>
      {error && <Alert role="alert" color="red">{error}</Alert>}
      {result && !result.success && <Alert role="alert" color="red">{result.error.message}</Alert>}
      <Table aria-label="Allowed GitOps hosts">
        <Table.Thead><Table.Tr>{["Git host", "Added by", "Actions"].map((h) => <Table.Th key={h}>{h}</Table.Th>)}</Table.Tr></Table.Thead>
        <Table.Tbody>
          {hosts.map((entry) => (
            <Table.Tr key={entry.host}>
              <Table.Td>{entry.host}</Table.Td><Table.Td>{entry.createdBy}</Table.Td>
              <Table.Td><AppButton intent="danger" confirmMessage="Remove this Git host? Changes can no longer be pushed to it." size="xs" variant="light" color="red" onClick={() => { void controller.removeGitHost(entry.host, token).then(done); }}>Remove</AppButton></Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
      <Button mt="xs" variant="light" onClick={add}>Allow a Git host</Button>
      {form && <RoutingFormDialog request={form} onClose={() => setForm(null)} />}
    </>
  );
}

export function RoutingPlatform({ controller, token }: PlatformProps) {
  const { result, reload } = useRoutingRead(() => controller.read(E.platformSettings, {}, token), "platform-settings");
  const [form, setForm] = useState<FormRequest | null>(null);
  const current = result?.success ? (result.data as Versioned) : null;
  const edit = () => setForm({
    title: "Platform settings", fields: PLATFORM_FIELDS, initial: toDraft(PLATFORM_FIELDS, current!),
    submit: async (body) => {
      const outcome = await controller.change({ method: "PUT", path: E.platformSettings, ids: {}, version: current!.version, body }, token);
      reload();
      return message(outcome);
    }
  });
  return (
    <Card withBorder my="sm">
      <Title order={4}>Platform</Title>
      <Alert my="sm">Platform administrators only. Changes are not applied until the lease and a Git host are set; an empty field stays unset.</Alert>
      {result && !result.success && <Alert role="alert" color="red">{result.error.message}</Alert>}
      {current && <Code block>{JSON.stringify(current, null, 2)}</Code>}
      <Button my="sm" disabled={!current} onClick={edit}>Edit platform settings</Button>
      <GitHosts controller={controller} token={token} />
      {form && <RoutingFormDialog request={form} onClose={() => setForm(null)} />}
    </Card>
  );
}
