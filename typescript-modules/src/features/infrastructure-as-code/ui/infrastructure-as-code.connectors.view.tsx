"use client";

import { FormPage } from "../../../shared/ui/form-page";
import { FIELD_RULES } from "../../../shared/field-rules";
import { useEffect, useMemo, useState } from "react";
import { Alert, Badge, Code, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { Disclosure } from "../../../shared/ui/disclosure";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { AppSecretInput } from "../../../shared/ui/inputs/secret-input";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { CloudConnectionHttpAdapter } from "../adapter/infrastructure-as-code.adapter";
import { CloudConnectionsController } from "../controller/infrastructure-as-code.controller";
import { CONNECTOR_PROVIDERS, type CloudProvider, identityOf, needsApproval, providerModel } from "../models/infrastructure-as-code.model";
import { CloudConnectionsState } from "../state/infrastructure-as-code.state";
import { RegionInput } from "../../../shared/ui/inputs/region-input";
import { ServerConnections } from "../../server-deployment";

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

function ConnectionForm({ state, controller, token, onSaved }: PartProps & { readonly onSaved: () => void }) {
  const { draft, editing } = state;
  const model = providerModel(draft.provider);
  return (
      <form onSubmit={(e) => { e.preventDefault(); if (!editing && signInUnavailable(state)) return; void controller.save(token).then((saved) => { if (saved) onSaved(); }); }}>
        <Stack gap={8}>
          <AppSelect label="Provider" description="The sign-in method follows the provider and is shown below. Cannot be changed later." disabled={Boolean(editing)} allowDeselect={false} value={draft.provider} data={CONNECTOR_PROVIDERS.map((p) => ({ value: p.provider, label: p.label }))} onChange={(v) => v && controller.choose(v as CloudProvider)} />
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
          <Group gap={8}>
            <AppButton type="submit" loading={state.isLoading}>{editing ? "Save changes" : "Add connection"}</AppButton>
          </Group>
        </Stack>
      </form>
  );
}

function ConnectionList({ state, controller, token }: PartProps) {
  if (state.connections.length === 0) {
    if (state.isLoading) return <TableSkeleton rows={3} columns={5} />;
    return (
      <Paper withBorder p={16}>
        <Text size="sm" fw={600}>No connections yet</Text>
        <Text size="sm" c="dimmed">Add your cloud account or service once. Deployments and infrastructure then use it.</Text>
      </Paper>
    );
  }
  return (
    <Table.ScrollContainer minWidth={720}>
      <Table>
        <Table.Thead>
          <Table.Tr><Table.Th>Name</Table.Th><Table.Th>Provider</Table.Th><Table.Th>Status</Table.Th><Table.Th>Verified identity</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {state.connections.map((c) => (
            <Table.Tr key={c.connectionId}>
              <Table.Td>{c.name}</Table.Td>
              <Table.Td>{providerModel(c.provider).label}</Table.Td>
              <Table.Td><Badge size="xs" color={needsApproval(c) ? THEME_STATUS_COLOR.pending : statusColor(c.status)}>{needsApproval(c) ? "Awaiting approval" : statusLabel(c.status)}</Badge></Table.Td>
              <Table.Td>{c.identity ? <Code>{c.identity.principal}</Code> : "not verified"}</Table.Td>
              <Table.Td ta="right">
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
              <AppTextInput label="Host" description="Host or host:port, without https:// or a path." required {...FIELD_RULES.host} value={state.hostDraft} onChange={(e) => controller.changeHost(e.currentTarget.value)} />
              <AppButton type="submit" loading={state.isLoading}>Allow host</AppButton>
            </Group>
          </form>
        )}
      </Stack>
    </Paper>
  );
}

export function ConnectorsViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const [, setTick] = useState(0);
  const [adding, setAdding] = useState(false);
  const { state, controller } = useMemo(() => {
    const state = new CloudConnectionsState();
    return { state, controller: new CloudConnectionsController(state, new CloudConnectionHttpAdapter(baseUrl), () => setTick((t) => t + 1)) };
  }, [baseUrl]);
  useEffect(() => { if (token) void controller.load(token); }, [controller, token]);
  if (!token) return <SignInRequired title="Connectors" onSignIn={onSignIn} />;
  return (
    <Stack gap={16}>
      <SectionHeader title="Connectors" subtitle="Connect AWS, Google Cloud, Azure or any HTTP service." actions={<AppButton onClick={() => { controller.edit(null); setAdding(true); }}>Add a connection</AppButton>} />
      {state.errorMessage && (
        <NoticeAlert
          notice={{ ok: false, text: state.errorMessage }}
          actions={
            <AppButton compact intent="secondary" loading={state.isLoading} onClick={() => void controller.load(token)}>Try again</AppButton>
          }
        />
      )}
      <ConnectionList state={state} controller={controller} token={token} />
      <ConnectionDetails state={state} />
      <ServerConnections token={token} baseUrl={baseUrl} />
      <FormPage opened={adding || Boolean(state.editing)} onClose={() => { setAdding(false); controller.edit(null); }} centered size="lg" trapFocus closeOnEscape title={state.editing ? `Edit ${state.editing.name}` : "Add a connection"}>
        <Stack gap={UI_SPACE.lg}>
          {state.errorMessage && <NoticeAlert notice={{ ok: false, text: state.errorMessage }} />}
          <ConnectionForm state={state} controller={controller} token={token} onSaved={() => setAdding(false)} />
        </Stack>
      </FormPage>
      <Disclosure label={state.approvals.length > 0 ? `Approvals and allowed hosts (${state.approvals.length} waiting)` : "Approvals and allowed hosts"} forceOpen={state.approvals.length > 0}>
        <AdminPanel state={state} controller={controller} token={token} />
      </Disclosure>
    </Stack>
  );
}
