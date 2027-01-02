"use client";

/**
 * Routing settings views: app traffic policy and the cluster's delivery settings.
 */
import { useState } from "react";
import { Card, Code, Group, ScrollArea, Stack, Table, Text, Title } from "@mantine/core";
import type { Result } from "../../../shared/client-kernel/index";
import { ROUTING_ENDPOINTS as E } from "../../../shared/constants/routing.constants";
import { UI_SPACE } from "../../../shared/theme/theme";
import type { RoutingController } from "../controller/routing.controller";
import { BALANCING_FIELDS, BREAKER_FIELDS, DELIVERY_FIELDS, HOST_FIELDS, PLATFORM_FIELDS, POLICY_FIELDS, RETRY_FIELDS, TIMEOUT_FIELDS, toDraft, type Draft, type Field } from "../models/routing.model";
import { RoutingDetail, useRoutingRead } from "./routing.data.view";
import { RoutingFormDialog, type FormRequest } from "./routing.form.view";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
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
    <Stack gap={UI_SPACE.sm}>
      {result && !result.success && ((result.error as Error & { status?: number }).status === 404
        ? <NoticeAlert notice={{ ok: true, severity: "info", text: "No traffic policy yet for this application and environment." }} />
        : <NoticeAlert notice={{ ok: false, text: result.error.message }} />)}
      {policy && (
        <ScrollArea.Autosize mah={320}>
          <Code block>{JSON.stringify(policy, null, 2)}</Code>
        </ScrollArea.Autosize>
      )}
      <Group gap={UI_SPACE.sm} wrap="wrap">
        <AppButton disabled={!result} onClick={() => put("Traffic policy", E.appTrafficPolicy, POLICY_FIELDS, policy ?? { clusterId })}>{policy ? "Replace policy" : "Create policy"}</AppButton>
        {policy && SECTIONS.map(([title, path, fields, key]) => <AppButton key={title} intent="subtle" onClick={() => put(title, path, fields, key ? ((policy[key] as Draft) ?? {}) : policy)}>{title}</AppButton>)}
        {policy && <AppButton intent="ghost" onClick={showHistory}>History</AppButton>}
      </Group>
      {form && <RoutingFormDialog request={form} onClose={() => setForm(null)} />}
      {history !== null && <RoutingDetail title="Policy history" data={history} onClose={() => setHistory(null)} />}
    </Stack>
  );
}

export function RoutingPolicy(props: Props) {
  const [appId, setAppId] = useState("");
  const [environment, setEnvironment] = useState("");
  const [target, setTarget] = useState<{ appId: string; environment: string } | null>(null);
  return (
    <Stack gap={UI_SPACE.lg}>
      <form onSubmit={(e) => { e.preventDefault(); setTarget({ appId, environment }); }}>
      <Group align="flex-end" wrap="wrap" gap={UI_SPACE.sm}>
        <RefInput label="Application ID" required value={appId} onChange={(e) => setAppId(e.currentTarget.value.trim())} />
        <RefInput label="Environment" required value={environment} onChange={(e) => setEnvironment(e.currentTarget.value.trim())} />
        <AppButton type="submit">Load policy</AppButton>
      </Group>
      </form>
      {target && <Policy key={`${target.appId}:${target.environment}`} {...props} {...target} />}
    </Stack>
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
    <Stack gap={UI_SPACE.sm}>
      <NoticeAlert notice={{ ok: true, severity: "info", text: "Only a platform administrator can save these. Changes cannot be planned until they are set." }} />
      {result && !result.success && <NoticeAlert notice={{ ok: false, text: result.error.message }} />}
      {current && current.version > 0 && (
        <ScrollArea.Autosize mah={320}>
          <Code block>{JSON.stringify(current, null, 2)}</Code>
        </ScrollArea.Autosize>
      )}
      <Group wrap="wrap" gap={UI_SPACE.sm}>
        <AppButton disabled={!current} onClick={edit}>Edit delivery settings</AppButton>
      </Group>
      {form && <RoutingFormDialog request={form} onClose={() => setForm(null)} />}
    </Stack>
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
    <Stack gap={UI_SPACE.sm}>
      {error && <NoticeAlert notice={{ ok: false, text: error }} />}
      {result && !result.success && <NoticeAlert notice={{ ok: false, text: result.error.message }} />}
      {hosts.length > 0 ? (
        <Table.ScrollContainer minWidth={480}>
          <Table aria-label="Allowed GitOps hosts">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Git host</Table.Th>
                <Table.Th>Added by</Table.Th>
                <Table.Th ta="right">Actions</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {hosts.map((entry) => (
                <Table.Tr key={entry.host}>
                  <Table.Td>{entry.host}</Table.Td>
                  <Table.Td>{entry.createdBy}</Table.Td>
                  <Table.Td ta="right">
                    <AppButton
                      compact
                      intent="danger"
                      confirmMessage="Remove this Git host? Changes can no longer be pushed to it."
                      onClick={() => { void controller.removeGitHost(entry.host, token).then(done); }}
                    >
                      Remove
                    </AppButton>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      ) : (
        result?.success && <Text size="sm" c="dimmed">No allowed GitOps hosts configured yet.</Text>
      )}
      <Group wrap="wrap" gap={UI_SPACE.sm}>
        <AppButton intent="subtle" onClick={add}>Allow a Git host</AppButton>
      </Group>
      {form && <RoutingFormDialog request={form} onClose={() => setForm(null)} />}
    </Stack>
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
    <Card withBorder>
      <Stack gap={UI_SPACE.lg}>
        <Title order={4}>Platform</Title>
        <NoticeAlert notice={{ ok: true, severity: "info", text: "Platform administrators only. Changes are not applied until the lease and a Git host are set; an empty field stays unset." }} />
        {result && !result.success && <NoticeAlert notice={{ ok: false, text: result.error.message }} />}
        {current && current.version === 0 && <Text size="sm" c="dimmed">No platform settings saved yet.</Text>}
        {current && current.version > 0 && (
          <ScrollArea.Autosize mah={320}>
            <Code block>{JSON.stringify(current, null, 2)}</Code>
          </ScrollArea.Autosize>
        )}
        <Group wrap="wrap" gap={UI_SPACE.sm}>
          <AppButton disabled={!current} onClick={edit}>Edit platform settings</AppButton>
        </Group>
        <GitHosts controller={controller} token={token} />
      </Stack>
      {form && <RoutingFormDialog request={form} onClose={() => setForm(null)} />}
    </Card>
  );
}
