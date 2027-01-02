"use client";

import { FIELD_RULES } from "../../../shared/field-rules";
import { useEffect, useMemo, useState } from "react";
import { IconActivity, IconBrandAws, IconBrandAzure, IconBrandDocker, IconBrandGit, IconBrandGoogle, IconCircleCheck, IconPlugConnected, IconServer, IconWorld } from "@tabler/icons-react";
import { Alert, Badge, Code, Group, Paper, SimpleGrid, Stack, Table, Tabs, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { Disclosure } from "../../../shared/ui/disclosure";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import { AppTextInput } from "../../../shared/ui/inputs";
import { AppSecretInput } from "../../../shared/ui/inputs/secret-input";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { CloudConnectionHttpAdapter } from "../adapter/infrastructure-as-code.adapter";
import { CloudConnectionsController } from "../controller/infrastructure-as-code.controller";
import { CONNECTOR_PROVIDERS, type CloudProvider, identityOf, needsApproval, providerModel } from "../models/infrastructure-as-code.model";
import { CloudConnectionsState } from "../state/infrastructure-as-code.state";
import { RegionInput } from "../../../shared/ui/inputs/region-input";

const statusColor = (status: string) => (status === "CONNECTED" ? "green" : status === "INVALID" ? "red" : status === "DISCONNECTED" ? "gray" : "yellow");

const statusLabel = (status: string) => status.charAt(0) + status.slice(1).toLowerCase().replaceAll("_", " ");

interface PartProps {
  readonly state: CloudConnectionsState;
  readonly controller: CloudConnectionsController;
  readonly token: string;
}

/** A cloud provider whose sign-in values this installation cannot supply. */
function signInUnavailable(state: CloudConnectionsState): boolean {
  const model = providerModel(state.draft.provider);
  const trust = state.trust.find((t) => t.provider === model.provider);
  return !model.usesToken && trust !== undefined && !(trust.issuer && trust.subject && trust.audience);
}

function TrustSetup({ state }: Pick<PartProps, "state">) {
  const model = providerModel(state.draft.provider);
  const trust = state.trust.find((t) => t.provider === model.provider);
  if (signInUnavailable(state)) {
    return (
      <Alert color="yellow" title="Cloud sign-in is not available on this installation">
        <Stack gap={8}>
          <Text size="sm">Missing: the identity token file <Code>{model.provider.toLowerCase()}</Code> in the folder set by <Code>iac.connectors.identity_token_dir</Code>, so {model.label} has nothing to trust.</Text>
          <Text size="sm">Where to set it: run the platform in a Kubernetes cluster whose service account issuer is a public HTTPS address (the platform deployment already mounts the token), then add that issuer as an identity provider in {model.label}. A local run has neither. Access keys are not accepted. An HTTP token connection still works.</Text>
        </Stack>
      </Alert>
    );
  }
  return (
    <Alert color="olive" title={model.usesToken ? "How the token is kept" : "Set up trust in the cloud first"}>
      <Stack gap={8}>
        <Text size="sm">{model.grant}</Text>
        {trust && !model.usesToken && [["Issuer", trust.issuer], ["Subject", trust.subject], ["Audience", trust.audience]].map(([label, value]) => (
          <Group key={label} gap={8}>
            <Text size="sm" fw={600}>{label}</Text>
            <Code>{value}</Code>
          </Group>
        ))}
      </Stack>
    </Alert>
  );
}

function ConnectionForm({ state, controller, token, onSaved, onCancel }: PartProps & { readonly onSaved: () => void; readonly onCancel?: () => void }) {
  const { draft, editing } = state;
  const model = providerModel(draft.provider);
  return (
      <form onSubmit={(e) => { e.preventDefault(); if (!editing && signInUnavailable(state)) return; void controller.save(token).then((saved) => { if (saved) onSaved(); }); }}>
        <Stack gap={8}>
          <TrustSetup state={state} />
          <AppTextInput label="Name" description="3 to 64 characters, shown in the list." required value={draft.name} onChange={(e) => controller.change({ name: e.currentTarget.value })} />
          {model.fields.map((f) => (
            <AppTextInput key={f.key} label={f.label} description={f.help} required pattern={f.pattern} title={f.title} disabled={Boolean(editing) && (f.key === "accountId" || f.key === "projectId")} value={draft.fields[f.key] ?? ""} onChange={(e) => controller.change({ fields: { ...draft.fields, [f.key]: e.currentTarget.value } })} />
          ))}
          {model.usesRegions && (
            <SimpleGrid cols={{ base: 1, sm: 2 }}>
              <RegionInput cloud={draft.provider === "GCP" ? "gcp" : "aws"} label="Default region" description="Used when none is chosen, for example us-east-1." required value={draft.defaultRegion} onChange={(e) => controller.change({ defaultRegion: e.currentTarget.value })} />
              <RegionInput cloud={draft.provider === "GCP" ? "gcp" : "aws"} multiple label="Allowed regions (comma separated)" description="The only regions the platform may use." required value={draft.allowedRegions} onChange={(e) => controller.change({ allowedRegions: e.currentTarget.value })} />
            </SimpleGrid>
          )}
          {model.usesToken && (
            <AppSecretInput label={editing ? "New token (leave empty to keep the current one)" : "Token"} description="The bearer token the service expects. Saved to secrets management from here." required={!editing} autoComplete="off" value={draft.token} onChange={(e) => controller.change({ token: e.currentTarget.value })} />
          )}
          {model.usesToken && (
            <Disclosure label="Optional settings (encryption key, private address)">
              <AppTextInput label="Key address (only the first time for your team)" description="Cloud Key Management Service URI that encrypts your team's secrets. Leave empty if your team already has one." value={draft.keyAddress} onChange={(e) => controller.change({ keyAddress: e.currentTarget.value })} />
              {state.privateRanges.length > 0 || draft.fields.allowedPrivateCidr ? (
                <AppTextInput label="Allowed private range (optional, platform administrators)" description={`Needed only for a service on a private address. A CIDR inside ${state.privateRanges.join(", ")}. Empty keeps private addresses blocked.`} value={draft.fields.allowedPrivateCidr ?? ""} onChange={(e) => controller.change({ fields: { ...draft.fields, allowedPrivateCidr: e.currentTarget.value } })} />
              ) : (
                <Text size="sm" c="dimmed">This platform blocks private addresses, so the service must have a public one.</Text>
              )}
            </Disclosure>
          )}
          {state.errorMessage && <NoticeAlert notice={{ ok: false, text: state.errorMessage }} />}
          <Group gap={8}>
            <AppButton type="submit" loading={state.isLoading}>{editing ? "Save changes" : `Connect ${model.label}`}</AppButton>
            {(editing || onCancel) && <AppButton type="button" intent="secondary" onClick={() => { controller.edit(null); onCancel?.(); }}>Cancel</AppButton>}
          </Group>
        </Stack>
      </form>
  );
}

function ConnectionList({ state, controller, token, connections }: PartProps & { readonly connections: CloudConnectionsState["connections"] }) {
  if (connections.length === 0) {
    if (state.isLoading) return <TableSkeleton rows={3} columns={4} />;
    return <Text size="sm" c="dimmed">No connections yet. Add one once; deployments and infrastructure then use it.</Text>;
  }
  return (
    <Table.ScrollContainer minWidth={640}>
      <Table>
        <Table.Thead>
          <Table.Tr><Table.Th>Name</Table.Th><Table.Th>Status</Table.Th><Table.Th>Verified identity</Table.Th><Table.Th ta="right" className="table-actions">Actions</Table.Th></Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {connections.map((c) => (
            <Table.Tr key={c.connectionId}>
              <Table.Td>{c.name}</Table.Td>
              <Table.Td><Badge size="xs" color={needsApproval(c) ? THEME_STATUS_COLOR.pending : statusColor(c.status)}>{needsApproval(c) ? "Awaiting approval" : statusLabel(c.status)}</Badge></Table.Td>
              <Table.Td>{c.identity ? <Code>{c.identity.principal}</Code> : "not verified"}</Table.Td>
              <Table.Td ta="right" className="table-actions">
                <Group gap={UI_SPACE.sm} justify="flex-end" wrap="wrap">
                  <AppButton compact intent="secondary" disabled={state.isLoading || needsApproval(c)} onClick={() => void controller.validate(token, c)}>Test connection</AppButton>
                  <AppButton compact intent="secondary" disabled={state.isLoading} onClick={() => controller.edit(c)}>Edit</AppButton>
                  <AppButton compact intent="secondary" disabled={state.isLoading || needsApproval(c)} onClick={() => void controller.showDetails(token, c)}>Details</AppButton>
                  <AppButton compact intent="secondary" disabled={state.isLoading || c.status === "DISCONNECTED"} onClick={() => void controller.disconnect(token, c)}>Disconnect</AppButton>
                </Group>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

function ConnectionDetails({ state }: Pick<PartProps, "state">) {
  const details = state.details;
  if (!details) return null;
  const rows: readonly [string, string][] = [
    ["Identity", details.identity?.principal ?? "not verified"],
    ["Regions", details.regions.map((r) => r.region).join(", ")],
    ["Quotas", details.quotas.map((q) => `${q.service} ${q.metric}: ${q.used} of ${q.limit} (${q.region})`).join("; ")],
    ["Services", details.services.map((s) => `${s.name}${s.enabled ? "" : " (disabled)"}`).join(", ")]
  ];
  return (
    <Paper withBorder p={16}>
      <Stack gap={8}>
        <SectionHeader title="Connection details" subtitle={state.connections.find((c) => c.connectionId === details.connectionId)?.name ?? details.connectionId} />
        {details.errors.map((message) => <Alert key={message} color="yellow">{message}</Alert>)}
        {rows.map(([label, value]) => (
          <Group key={label} gap={UI_SPACE.sm} wrap="wrap" align="start">
            <Text size="sm" fw={600} miw={96}>{label}</Text>
            <Text size="sm" style={{ flex: 1, minWidth: 0, overflowWrap: "anywhere" }}>{value || "none reported"}</Text>
          </Group>
        ))}
      </Stack>
    </Paper>
  );
}

function AdminPanel({ state, controller, token }: PartProps) {
  return (
    <Paper withBorder p={16}>
      <Stack gap={8}>
        {state.isAdmin && (
          <>
            <SectionHeader title="Waiting for approval" subtitle="Check that the tenant really owns this role or account. You cannot approve your own connection." />
            {state.approvals.length === 0 && <Text size="sm" c="dimmed">Nothing is waiting.</Text>}
            {state.approvals.map((c) => (
              <Group key={c.connectionId} justify="space-between" wrap="wrap" gap={UI_SPACE.sm}>
                <Text size="sm">Tenant {c.tenantId}, {c.name} ({providerModel(c.provider).label}), created by {c.createdBy}. {identityOf(c)}</Text>
                <AppButton compact intent="secondary" disabled={state.isLoading} onClick={() => void controller.approve(token, c)}>Approve</AppButton>
              </Group>
            ))}
          </>
        )}
        <SectionHeader title="Allowed hosts for HTTP tokens" subtitle="A token is only sent to a host on this list." />
        {state.hosts.map((h) => (
          <Group key={h.host} justify="space-between" wrap="wrap" gap={UI_SPACE.sm}>
            <Code>{h.host}</Code>
            {state.isAdmin && <AppButton compact intent="danger" confirmMessage="Remove this host? Tokens are no longer sent to it." disabled={state.isLoading} onClick={() => void controller.removeHost(token, h.host)}>Remove</AppButton>}
          </Group>
        ))}
        {state.hosts.length === 0 && <Text size="sm" c="dimmed">No host is allowed yet. A platform administrator adds them here.</Text>}
        {state.isAdmin && (
          <form onSubmit={(e) => { e.preventDefault(); void controller.addHost(token); }}>
            <Group align="flex-end" wrap="wrap" gap={UI_SPACE.sm}>
              <AppTextInput style={{ flex: "1 1 280px" }} label="Host" description="Host or host:port, without https:// or a path." required {...FIELD_RULES.host} value={state.hostDraft} onChange={(e) => controller.changeHost(e.currentTarget.value)} />
              <AppButton type="submit" loading={state.isLoading}>Allow host</AppButton>
            </Group>
          </form>
        )}
      </Stack>
    </Paper>
  );
}

const ICONS: Record<string, React.ReactNode> = {
  AWS: <IconBrandAws size={20} />, GCP: <IconBrandGoogle size={20} />, AZURE: <IconBrandAzure size={20} />, HTTP: <IconWorld size={20} />,
  servers: <IconServer size={20} />, monitoring: <IconActivity size={20} />, git: <IconBrandGit size={20} />, docker: <IconBrandDocker size={20} />
};

function RailItem({ value, label, detail, connected, waiting }: Readonly<{ value: string; label: string; detail?: string; connected?: boolean; waiting?: number }>) {
  return (
    <Tabs.Tab
      value={value}
      leftSection={ICONS[value] ?? <IconPlugConnected size={18} />}
      rightSection={waiting ? <Badge size="xs" color={THEME_STATUS_COLOR.pending} className="tabular-nums">{waiting}</Badge> : connected ? <IconCircleCheck size={16} color="var(--mantine-color-green-6)" aria-label="Connected" /> : undefined}
    >
      <Stack gap={1} miw={0}>
        <Text size="sm" fw={600} lh={1.3} truncate>{label}</Text>
        {detail && <Text size="xs" c="dimmed" lh={1.25} truncate>{detail}</Text>}
      </Stack>
    </Tabs.Tab>
  );
}

function ProviderPanel({ state, controller, token, provider }: PartProps & { readonly provider: CloudProvider }) {
  const [adding, setAdding] = useState(false);
  const model = providerModel(provider);
  const connections = state.connections.filter((c) => c.provider === provider);
  const editing = state.editing?.provider === provider ? state.editing : null;
  const showForm = adding || Boolean(editing) || (state.loaded && connections.length === 0);
  const stop = () => setAdding(false);
  return (
    <Stack gap={16}>
      <SectionHeader title={model.label} actions={!showForm && <AppButton onClick={() => { controller.choose(provider); setAdding(true); }}>Add a connection</AppButton>} />
      <ConnectionList state={state} controller={controller} token={token} connections={connections} />
      {showForm && (
        <Stack gap={8}>
          <Text size="sm" fw={600}>{editing ? `Edit ${editing.name}` : "Add a connection"}</Text>
          <ConnectionForm state={state} controller={controller} token={token} onSaved={stop} onCancel={adding ? stop : undefined} />
        </Stack>
      )}
      {connections.some((c) => c.connectionId === state.details?.connectionId) && <ConnectionDetails state={state} />}
    </Stack>
  );
}

export interface ConnectorCategory {
  readonly value: string;
  readonly label: string;
  readonly description?: string;
  readonly phrase?: string;
  readonly content: React.ReactNode;
}

export interface ConnectorsViewProps {
  readonly token: string;
  readonly baseUrl: string;
  readonly onSignIn: () => void;
  readonly servers?: React.ReactNode;
  readonly monitoring?: React.ReactNode;
  readonly defaultCategory?: string;
  readonly extraCategories?: readonly ConnectorCategory[];
}

function hasSlot(node: React.ReactNode): boolean {
  return node !== undefined && node !== null && node !== false;
}

function formatCategorySubtitle(phrases: readonly string[]): string {
  if (phrases.length === 1) return `Choose what you want to connect: ${phrases[0]}.`;
  if (phrases.length === 2) return `Choose what you want to connect: ${phrases[0]} or ${phrases[1]}.`;
  return `Choose what you want to connect: ${phrases.slice(0, -1).join(", ")}, or ${phrases[phrases.length - 1]}.`;
}

export function ConnectorsViewComponent({
  token,
  baseUrl,
  onSignIn,
  servers,
  monitoring,
  defaultCategory,
  extraCategories
}: ConnectorsViewProps) {
  const [, setTick] = useState(0);
  const { state, controller } = useMemo(() => {
    const state = new CloudConnectionsState();
    return { state, controller: new CloudConnectionsController(state, new CloudConnectionHttpAdapter(baseUrl), () => setTick((t) => t + 1)) };
  }, [baseUrl]);

  const showServers = hasSlot(servers);
  const showMonitoring = hasSlot(monitoring);
  const builtInTabs: readonly { value: string; label: string; phrase: string }[] = [
    { value: "cloud", label: "Cloud & HTTP", phrase: "cloud accounts and HTTP services" },
    ...(showServers ? [{ value: "servers", label: "SSH servers", phrase: "SSH servers" }] : []),
    ...(showMonitoring ? [{ value: "monitoring", label: "Monitoring sources", phrase: "monitoring sources" }] : [])
  ];
  const seenValues = new Set(builtInTabs.map((t) => t.value));
  const extraTabs = (extraCategories ?? []).filter((cat) => {
    if (!cat.value || seenValues.has(cat.value)) return false;
    seenValues.add(cat.value);
    return true;
  });
  const subtitle = formatCategorySubtitle([
    ...builtInTabs.map((t) => t.phrase),
    ...extraTabs.map((t) => t.phrase ?? t.label.toLowerCase())
  ]);

  const providers = CONNECTOR_PROVIDERS.map((p) => p.provider);
  const slots = [
    ...builtInTabs.filter((t) => t.value !== "cloud").map((t) => ({ value: t.value, label: t.label })),
    ...extraTabs.map((t) => ({ value: t.value, label: t.label }))
  ];
  const known = new Set<string>([...providers, ...slots.map((t) => t.value)]);
  const [activeTab, setActiveTab] = useState<string>(() => (defaultCategory && known.has(defaultCategory) ? defaultCategory : providers[0]!));
  const resolvedTab = known.has(activeTab) ? activeTab : providers[0]!;
  const select = (value: string | null) => {
    if (!value) return;
    const provider = providers.find((p) => p === value);
    if (provider) controller.choose(provider);
    setActiveTab(value);
  };
  const connectedTo = (provider: CloudProvider) => state.connections.filter((c) => c.provider === provider && c.status === "CONNECTED").length;
  const connectedProviders = providers.filter((p) => connectedTo(p) > 0).length;

  useEffect(() => { if (token) void controller.load(token); }, [controller, token]);
  if (!token) return <SignInRequired title="Connectors" onSignIn={onSignIn} />;

  return (
    <Stack gap={16}>
      <SectionHeader title="Connectors" subtitle={subtitle} actions={<Text size="sm" c="dimmed">{connectedProviders} of {providers.length} cloud services connected</Text>} />
      {state.errorMessage && (
        <NoticeAlert
          notice={{ ok: false, text: state.errorMessage }}
          actions={<AppButton compact intent="secondary" loading={state.isLoading} onClick={() => void controller.load(token)}>Try again</AppButton>}
        />
      )}
      <Tabs orientation="vertical" variant="pills" className="connector-tabs" value={resolvedTab} onChange={select} keepMounted={false}>
        <Tabs.List className="connector-rail" aria-label="Connection categories">
          {CONNECTOR_PROVIDERS.map((p) => {
            const count = connectedTo(p.provider);
            return <RailItem key={p.provider} value={p.provider} label={p.label} detail={count > 0 ? `${count} connected` : "Not connected"} connected={count > 0} waiting={state.approvals.filter((a) => a.provider === p.provider).length} />;
          })}
          {slots.map((t) => <RailItem key={t.value} value={t.value} label={t.label} />)}
        </Tabs.List>

        {providers.map((provider) => (
          <Tabs.Panel key={provider} value={provider} miw={0}>
            <Paper withBorder p={16}>
              <ProviderPanel state={state} controller={controller} token={token} provider={provider} />
            </Paper>
          </Tabs.Panel>
        ))}

        {showServers && (
          <Tabs.Panel value="servers" miw={0}>
            <Stack gap={16}>
              <Text size="sm" c="dimmed">Connect SSH servers for private server deployments.</Text>
              {servers}
            </Stack>
          </Tabs.Panel>
        )}

        {showMonitoring && (
          <Tabs.Panel value="monitoring" miw={0}>
            <Stack gap={16}>
              <Text size="sm" c="dimmed">Connect external metrics, logs, and tracing sources for observability.</Text>
              {monitoring}
            </Stack>
          </Tabs.Panel>
        )}

        {extraTabs.map((cat) => (
          <Tabs.Panel key={cat.value} value={cat.value} miw={0}>
            <Stack gap={16}>
              {cat.description && <Text size="sm" c="dimmed">{cat.description}</Text>}
              {cat.content}
            </Stack>
          </Tabs.Panel>
        ))}
      </Tabs>
      <Disclosure label={state.approvals.length > 0 ? `Approvals and allowed hosts (${state.approvals.length} waiting)` : "Approvals and allowed hosts"} forceOpen={state.approvals.length > 0}>
        <AdminPanel state={state} controller={controller} token={token} />
      </Disclosure>
    </Stack>
  );
}
