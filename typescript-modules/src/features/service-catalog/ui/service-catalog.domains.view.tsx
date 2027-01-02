"use client";

import React, { useState } from "react";
import { Alert, Badge, Code, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { FIELD_RULES } from "../../../shared/field-rules";
import { AppButton } from "../../../shared/ui/action-button";
import { AppCheckbox, AppNumberInput, AppSelect, AppTagsInput, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { tone, word } from "../../../shared/utils.plain";
import { ServiceCatalogController } from "../controller/service-catalog.controller";
import { DnsProvider, DnsRecordModel, NetworkDomainModel } from "../models/service-catalog.domains.model";
import { ServiceCatalogState } from "../state/service-catalog.state";
import { DnsSettingsForm } from "./service-catalog.dns-settings.view";

interface Props {
  state: ServiceCatalogState;
  controller: ServiceCatalogController;
  token: string;
}

const PROVIDERS = [
  { value: "ROUTE53", label: "AWS Route 53" },
  { value: "CLOUD_DNS", label: "Google Cloud DNS" },
  { value: "TERRAFORM", label: "Managed by Terraform" }
];
const RECORD_TYPES = ["A", "AAAA", "CNAME", "TXT"];
const COLUMNS = { base: 1, sm: 2, lg: 3 };
const at = (domain: NetworkDomainModel, suffix = "") => `/api/v1/domains/${encodeURIComponent(domain.id)}${suffix}`;

interface Binding {
  port: number | string;
  provider: DnsProvider;
  zone: string;
  connection: string;
  primary: boolean;
  redirect: boolean;
}

function BindingFields({ value, set, state }: { value: Binding; set: (next: Binding) => void; state: ServiceCatalogState }) {
  return (
    <>
      <AppNumberInput label="Target port" description="Port your application listens on" required min={1} max={65535} value={value.port} onChange={(port) => set({ ...value, port })} />
      <AppSelect label="DNS provider" description="Who owns the DNS records" data={PROVIDERS} allowDeselect={false} value={value.provider} onChange={(v) => set({ ...value, provider: (v ?? "ROUTE53") as DnsProvider })} />
      <AppTextInput label="DNS zone" description="Route 53 hosted zone ID, or Cloud DNS managed zone name" required value={value.zone} onChange={(e) => set({ ...value, zone: e.currentTarget.value })} />
      {value.provider !== "TERRAFORM" && (
        <AppSelect searchable label="Cloud connection" description="Approved connection used to change records" required data={state.cloudConnections} emptyMessage="No approved cloud connection yet. Connect a cloud account first." value={value.connection} onChange={(v) => set({ ...value, connection: v ?? "" })} />
      )}
      <AppCheckbox label="Primary domain" checked={value.primary} onChange={(e) => set({ ...value, primary: e.currentTarget.checked })} />
      <AppCheckbox label="Redirect HTTP to HTTPS" checked={value.redirect} onChange={(e) => set({ ...value, redirect: e.currentTarget.checked })} />
    </>
  );
}

const bindingBody = (b: Binding) => ({
  targetPort: Number(b.port), dnsProvider: b.provider, dnsZoneRef: b.zone.trim(),
  ...(b.provider === "TERRAFORM" ? {} : { cloudConnectionId: b.connection }),
  primary: b.primary, redirectToHttps: b.redirect
});

function CreateDomain({ state, controller, token }: Props) {
  const [hostname, setHostname] = useState("");
  const [environment, setEnvironment] = useState("");
  const [appId, setAppId] = useState("");
  const [binding, setBinding] = useState<Binding>({ port: "", provider: "ROUTE53", zone: "", connection: "", primary: false, redirect: true });
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const body = { hostname: hostname.trim(), environment: environment.trim(), ...(appId.trim() ? { appId: appId.trim() } : {}), ...bindingBody(binding) };
    if (await controller.changeDomain({ method: "POST", path: "/api/v1/domains", body }, token)) setHostname("");
  };
  return (
    <form onSubmit={submit}>
      <Stack gap={8}>
        <SimpleGrid cols={COLUMNS} spacing={8}>
          <AppTextInput label="Hostname" description="For example api.example.com" required {...FIELD_RULES.hostname} value={hostname} onChange={(e) => setHostname(e.currentTarget.value)} />
          <RefInput label="Environment" required value={environment} onChange={(e) => setEnvironment(e.currentTarget.value)} />
          <RefInput label="Application ID" description="Optional" value={appId} onChange={(e) => setAppId(e.currentTarget.value)} />
          <BindingFields value={binding} set={setBinding} state={state} />
        </SimpleGrid>
        <Group justify="flex-end">
          <AppButton type="submit" loading={state.domainBusy} disabled={!token}>Add domain</AppButton>
        </Group>
      </Stack>
    </form>
  );
}

function RecordForm({ domain, record, controller, token, done, busy }: Omit<Props, "state"> & { domain: NetworkDomainModel; record: DnsRecordModel | null; done: () => void; busy: boolean }) {
  const challenge = domain.verification;
  const [type, setType] = useState(record?.type ?? "A");
  const [name, setName] = useState(record?.name ?? domain.hostname);
  const [ttl, setTtl] = useState<number | string>(record?.ttl ?? "");
  const [values, setValues] = useState<string[]>(record?.values ?? []);
  const useChallenge = () => {
    if (!challenge) return;
    setType("TXT");
    setName(challenge.recordName);
    setValues([challenge.expectedValue]);
  };
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const request = record
      ? { method: "PATCH" as const, path: at(domain, `/records/${record.id}`), body: { ttl: Number(ttl), values }, version: record.version }
      : { method: "POST" as const, path: at(domain, "/records"), body: { type, name: name.trim(), ttl: Number(ttl), values } };
    if (await controller.changeDomain(request, token)) done();
  };
  return (
    <form onSubmit={submit}>
      <Stack gap={8}>
        <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={8}>
          <AppSelect label="Type" data={RECORD_TYPES} allowDeselect={false} disabled={!!record} value={type} onChange={(v) => setType(v ?? "A")} />
          <AppTextInput label="Name" required disabled={!!record} value={name} onChange={(e) => setName(e.currentTarget.value)} />
          <AppNumberInput label="TTL (seconds)" required min={1} value={ttl} onChange={setTtl} />
          <AppTagsInput label="Values" description="Press Enter after each value" required value={values} onChange={setValues} />
        </SimpleGrid>
        <Group justify="flex-end" gap={8}>
          {!record && challenge && <AppButton compact intent="secondary" onClick={useChallenge}>Fill verification record</AppButton>}
          {record && <AppButton compact intent="secondary" onClick={done}>Cancel</AppButton>}
          <AppButton compact type="submit" loading={busy}>{record ? "Save record" : "Add record"}</AppButton>
        </Group>
      </Stack>
    </form>
  );
}

function Records({ state, controller, token, domain }: Props & { domain: NetworkDomainModel }) {
  const [editing, setEditing] = useState<DnsRecordModel | null>(null);
  if (domain.dnsProvider === "TERRAFORM") {
    return <Alert color="gray">Records of this domain are owned by Terraform. Change them in your Terraform code.</Alert>;
  }
  return (
    <Stack gap={8}>
      <Table.ScrollContainer minWidth={640}>
        <Table>
          <Table.Thead>
            <Table.Tr><Table.Th>Name</Table.Th><Table.Th>Type</Table.Th><Table.Th>TTL</Table.Th><Table.Th>Values</Table.Th><Table.Th>State</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {state.domainRecords.map((r) => (
              <Table.Tr key={r.id}>
                <Table.Td>{r.name}</Table.Td>
                <Table.Td>{r.type}</Table.Td>
                <Table.Td>{r.ttl}</Table.Td>
                <Table.Td><Code>{(r.values ?? []).join(", ")}</Code></Table.Td>
                <Table.Td><Badge size="xs" color={tone(r.state)}>{word(r.state)}</Badge></Table.Td>
                <Table.Td ta="right">
                  <Group gap={8} justify="flex-end" wrap="wrap">
                    <AppButton compact intent="secondary" onClick={() => setEditing(r)}>Edit</AppButton>
                    <AppButton compact intent="danger" confirmMessage={`Delete ${r.type} record ${r.name} from the DNS provider?`} onClick={() => void controller.changeDomain({ method: "DELETE", path: at(domain, `/records/${r.id}`), version: r.version }, token)}>Delete</AppButton>
                  </Group>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {state.domainRecords.length === 0 && <Text size="sm" c="dimmed">No records yet.</Text>}
      <RecordForm key={editing ? `${editing.id}:${editing.version}` : domain.id} busy={state.domainBusy} domain={domain} record={editing} controller={controller} token={token} done={() => setEditing(null)} />
    </Stack>
  );
}

function Gateway({ state, controller, token, domain }: Props & { domain: NetworkDomainModel }) {
  const [gatewayId, setGatewayId] = useState("");
  if (domain.gatewayId) {
    return (
      <Group gap={8} wrap="wrap">
        <Text size="sm">Gateway <Code>{domain.gatewayId}</Code></Text>
        <AppButton compact intent="secondary" confirmMessage="Detach this domain from its gateway?" onClick={() => void controller.changeDomain({ method: "DELETE", path: at(domain, "/gateway"), version: domain.version }, token)}>Detach</AppButton>
      </Group>
    );
  }
  return (
    <Group gap={8} align="flex-end" wrap="wrap">
      <RefInput label="Gateway ID" description="Mesh gateway to serve this domain (verified domains only)" value={gatewayId} onChange={(e) => setGatewayId(e.currentTarget.value)} />
      <AppButton compact loading={state.domainBusy} disabled={!gatewayId.trim()} onClick={() => void controller.changeDomain({ method: "POST", path: at(domain, "/gateway"), body: { gatewayId: gatewayId.trim() } }, token)}>Attach</AppButton>
    </Group>
  );
}

function DomainDetail(props: Props & { domain: NetworkDomainModel }) {
  const { domain, state, controller, token } = props;
  const [binding, setBinding] = useState<Binding>({
    port: domain.targetPort, provider: domain.dnsProvider ?? "ROUTE53", zone: domain.dnsZoneRef ?? "",
    connection: domain.cloudConnectionId ?? "", primary: domain.primary, redirect: domain.redirectToHttps
  });
  return (
    <Stack gap={8}>
      <SectionHeader title={domain.hostname} subtitle={`Certificate: ${word(state.certificateStatus || "NONE")}`} />
      {domain.verification && (
        <Alert color={tone(domain.verification.status)}>
          Ownership {word(domain.verification.status)}. Publish a TXT record <Code>{domain.verification.recordName}</Code> with value <Code>{domain.verification.expectedValue}</Code>, then verify.
        </Alert>
      )}
      <SimpleGrid cols={COLUMNS} spacing={8}>
        <BindingFields value={binding} set={setBinding} state={state} />
      </SimpleGrid>
      <Group justify="flex-end" gap={8} wrap="wrap">
        <AppButton compact loading={state.domainBusy} onClick={() => void controller.changeDomain({ method: "PATCH", path: at(domain), body: bindingBody(binding), version: domain.version }, token)}>Save changes</AppButton>
        <AppButton compact loading={state.domainBusy} intent="secondary" onClick={() => void controller.changeDomain({ method: "POST", path: at(domain, "/verify") }, token)}>Verify ownership</AppButton>
        <AppButton compact intent="danger" confirmMessage={`Delete ${domain.hostname}?`} onClick={() => void controller.changeDomain({ method: "DELETE", path: at(domain), version: domain.version }, token)}>Delete domain</AppButton>
      </Group>
      <Gateway {...props} />
      <Records {...props} />
    </Stack>
  );
}

export function DomainsPanel(props: Props) {
  const { state, controller, token } = props;
  const selected = state.domains.find((d) => d.id === state.selectedDomainId);
  return (
    <Paper withBorder p={16} w="100%">
      <Stack gap={8}>
        <SectionHeader title="Domains and DNS" count={state.domains.length} actions={<AppButton compact intent="secondary" disabled={!token} onClick={() => void controller.loadDomains(token)}>Refresh</AppButton>} />
        {state.domainError && <NoticeAlert notice={{ ok: false, text: state.domainError }} />}
        {state.domains.length === 0 && <Text size="sm" c="dimmed">No domains to show. Press Refresh, or add one below.</Text>}
        {state.domains.length > 0 && (
          <AppSelect searchable label="Domain" placeholder="Choose a domain to manage" data={state.domains.map((d) => ({ value: d.id, label: `${d.hostname} (${d.environment}, ${word(d.status)})` }))} value={state.selectedDomainId || null} onChange={(id) => void controller.selectDomain(id ?? "", token)} />
        )}
        {selected && <DomainDetail key={`${selected.id}:${selected.version}`} {...props} domain={selected} />}
        <DnsSettingsForm key={state.dnsSettings?.version ?? 0} settings={state.dnsSettings} busy={state.domainBusy} controller={controller} token={token} />
        <SectionHeader title="Add a domain" />
        <CreateDomain {...props} />
      </Stack>
    </Paper>
  );
}
