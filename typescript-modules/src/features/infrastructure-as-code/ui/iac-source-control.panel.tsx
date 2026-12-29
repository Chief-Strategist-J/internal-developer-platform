"use client";

import React, { useEffect, useState } from "react";
import { Alert, Badge, Code, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppAutocomplete, AppSelect } from "../../../shared/ui/inputs";
import { SectionHeader } from "../../../shared/ui/section-header";
import {
  BRANCH_POLICIES,
  Connection,
  RemoteRepository,
  Repository,
  RepositoryDraft
} from "../../source-control-integration/index";

export const IAC_SERVICE_REF = "infrastructure-as-code";
export const IAC_REQUIRED_PURPOSE = "write-branch";
export const IAC_SUPPORTED_PROVIDERS = ["github", "gitlab"] as const;

export interface IaCRepositoryRegistrationInput {
  connectionId: string;
  owner: string;
  name: string;
  branchPolicy: string;
}

export interface IaCScmAvailability {
  readonly supportedConnections: readonly Connection[];
  readonly activeConnections: readonly Connection[];
  readonly githubActive: boolean;
  readonly gitlabActive: boolean;
  readonly iacRepositories: readonly Repository[];
  readonly activeIacRepositories: readonly Repository[];
  readonly ready: boolean;
}

export function isIaCSupportedProvider(providerType: string): boolean {
  return providerType === "github" || providerType === "gitlab";
}

export function summarizeIaCScmAvailability(
  connections: readonly Connection[],
  repos: readonly Repository[]
): IaCScmAvailability {
  const supportedConnections = connections.filter((c) => isIaCSupportedProvider(c.providerType));
  const activeConnections = supportedConnections.filter((c) => c.state === "ACTIVE");
  const activeIds = new Set(activeConnections.map((c) => c.publicId));
  const iacRepositories = repos.filter((r) => r.serviceRef === IAC_SERVICE_REF);
  const activeIacRepositories = iacRepositories.filter(
    (r) => r.state === "ACTIVE" && r.purposes.includes(IAC_REQUIRED_PURPOSE) && activeIds.has(r.connectionId)
  );
  return {
    supportedConnections,
    activeConnections,
    githubActive: activeConnections.some((c) => c.providerType === "github"),
    gitlabActive: activeConnections.some((c) => c.providerType === "gitlab"),
    iacRepositories,
    activeIacRepositories,
    ready: activeIacRepositories.length > 0
  };
}

export function buildIaCRepositoryDraft(input: IaCRepositoryRegistrationInput): RepositoryDraft {
  return {
    connectionId: input.connectionId.trim(),
    owner: input.owner.trim(),
    name: input.name.trim(),
    serviceRef: IAC_SERVICE_REF,
    purposes: [IAC_REQUIRED_PURPOSE],
    branchPolicy: input.branchPolicy.trim() || "pr-only"
  };
}

export function validateIaCRepositoryInput(
  input: IaCRepositoryRegistrationInput,
  connections: readonly Connection[]
): Partial<Record<keyof IaCRepositoryRegistrationInput, string>> {
  const problems: Partial<Record<keyof IaCRepositoryRegistrationInput, string>> = {};
  const conn = connections.find((c) => c.publicId === input.connectionId);
  if (!conn) {
    problems.connectionId = "Choose a GitHub or GitLab connection.";
  } else if (!isIaCSupportedProvider(conn.providerType)) {
    problems.connectionId = "IaC supports only GitHub and GitLab connections.";
  } else if (conn.state !== "ACTIVE") {
    problems.connectionId = "Selected connection must be ACTIVE before registering a repository.";
  } else if (conn.scopes.length > 0 && !conn.scopes.includes(IAC_REQUIRED_PURPOSE)) {
    problems.connectionId = `Selected connection lacks the ${IAC_REQUIRED_PURPOSE} scope.`;
  }

  const owner = input.owner.trim();
  if (!owner || /\s/.test(owner) || owner.includes("\\") || owner.includes("..") || owner.startsWith("/") || owner.endsWith("/")) {
    problems.owner = "Enter a valid owner, organization, or GitLab group path.";
  }

  const name = input.name.trim();
  if (!name || /[\s/\\]/.test(name)) {
    problems.name = "Enter a valid repository name without spaces or slashes.";
  }

  if (input.branchPolicy && !(BRANCH_POLICIES as readonly string[]).includes(input.branchPolicy)) {
    problems.branchPolicy = "Choose pr-only or direct-allowed.";
  }
  return problems;
}

export interface IaCSourceControlPanelProps {
  connections: readonly Connection[];
  iacRepos: readonly Repository[];
  remoteRepos?: readonly RemoteRepository[];
  busy: boolean;
  loadingRemote?: boolean;
  loadError?: string;
  onVerify: () => void;
  onSelectConnection?: (connectionId: string) => void;
  onRegister: (draft: RepositoryDraft) => Promise<boolean>;
}

export function IaCSourceControlPanel({
  connections,
  iacRepos,
  remoteRepos = [],
  busy,
  loadingRemote = false,
  loadError,
  onVerify,
  onSelectConnection,
  onRegister
}: Readonly<IaCSourceControlPanelProps>) {
  const availability = summarizeIaCScmAvailability(connections, iacRepos);
  const [connectionId, setConnectionId] = useState("");
  const [owner, setOwner] = useState("");
  const [name, setName] = useState("");
  const [branchPolicy, setBranchPolicy] = useState<string>("pr-only");
  const [shown, setShown] = useState(false);

  const firstActiveId = availability.activeConnections[0]?.publicId ?? "";
  useEffect(() => {
    if (!connectionId && firstActiveId) {
      setConnectionId(firstActiveId);
      onSelectConnection?.(firstActiveId);
    }
  }, [firstActiveId, connectionId, onSelectConnection]);

  const githubAny = availability.supportedConnections.find((c) => c.providerType === "github");
  const gitlabAny = availability.supportedConnections.find((c) => c.providerType === "gitlab");
  const remoteOwners = [...new Set(remoteRepos.map((r) => r.owner))];
  const remoteNames = remoteRepos.filter((r) => r.owner === owner.trim()).map((r) => r.name);
  const onlyOwner = remoteOwners.length === 1 ? remoteOwners[0]! : "";
  useEffect(() => {
    if (onlyOwner) setOwner((current) => current || onlyOwner);
  }, [onlyOwner]);
  const problems = validateIaCRepositoryInput({ connectionId, owner, name, branchPolicy }, connections);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setShown(true);
    if (Object.keys(problems).length > 0) return;
    const ok = await onRegister(buildIaCRepositoryDraft({ connectionId, owner, name, branchPolicy }));
    if (ok) {
      setOwner("");
      setName("");
      setShown(false);
    }
  };

  return (
    <Paper withBorder p={16} w="100%">
      <Stack gap={8}>
        <SectionHeader
          title="Source control & IaC repository"
          subtitle={`Verify GitHub or GitLab connectivity and register a repository with serviceRef "${IAC_SERVICE_REF}" and purpose "${IAC_REQUIRED_PURPOSE}".`}
          badge={<Badge size="xs" variant="dot" color={availability.ready ? "green" : "orange"}>{availability.ready ? "Ready" : "Repository required"}</Badge>}
          actions={<AppButton intent="secondary" compact loading={busy} onClick={onVerify}>Verify connections</AppButton>}
        />
        <Group wrap="wrap" gap={8}>
          <Badge size="sm" variant="light" color={availability.githubActive ? "green" : githubAny ? "orange" : "gray"}>
            GitHub: {availability.githubActive ? "Active" : githubAny ? githubAny.state : "Not connected"}
          </Badge>
          <Badge size="sm" variant="light" color={availability.gitlabActive ? "green" : gitlabAny ? "orange" : "gray"}>
            GitLab: {availability.gitlabActive ? "Active" : gitlabAny ? gitlabAny.state : "Not connected"}
          </Badge>
          <Badge size="sm" variant="outline" className="tabular-nums">
            Active IaC repositories: {availability.activeIacRepositories.length}
          </Badge>
        </Group>
        {loadError && (
          <Alert p={8} color="orange" variant="light" role="status">
            {loadError}
          </Alert>
        )}
        {!availability.activeConnections.length && (
          <Alert p={8} color="orange" variant="light">
            No active GitHub or GitLab connection found. Connect GitHub or GitLab in Source control integration before registering an IaC repository.
          </Alert>
        )}
        {availability.iacRepositories.length > 0 && (
          <Table.ScrollContainer minWidth={640}>
            <Table striped highlightOnHover fz="sm" verticalSpacing={8}>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Repository</Table.Th>
                  <Table.Th>Provider</Table.Th>
                  <Table.Th>Default branch</Table.Th>
                  <Table.Th>Policy</Table.Th>
                  <Table.Th>Purposes</Table.Th>
                  <Table.Th>State</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {availability.iacRepositories.map((repo) => {
                  const conn = connections.find((c) => c.publicId === repo.connectionId);
                  return (
                    <Table.Tr key={repo.publicId}>
                      <Table.Td><Text size="sm" fw={600}>{repo.owner}/{repo.name}</Text></Table.Td>
                      <Table.Td>{conn?.providerType ?? "—"}</Table.Td>
                      <Table.Td><Code>{repo.defaultBranch ?? "—"}</Code></Table.Td>
                      <Table.Td><Badge size="xs" variant="light">{repo.branchPolicy ?? "pr-only"}</Badge></Table.Td>
                      <Table.Td>
                        <Group gap={4} wrap="wrap">
                          {repo.purposes.map((purpose) => (
                            <Badge key={purpose} size="xs" variant="outline">{purpose}</Badge>
                          ))}
                        </Group>
                      </Table.Td>
                      <Table.Td><Badge size="xs" variant="dot" color={repo.state === "ACTIVE" ? "green" : "orange"}>{repo.state}</Badge></Table.Td>
                    </Table.Tr>
                  );
                })}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
        <form noValidate onSubmit={(e) => void handleSubmit(e)}>
          <Stack gap={8}>
            <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={8} verticalSpacing={8}>
              <AppSelect
                searchable
                label="GitHub / GitLab connection"
                description="Active source-control connection for IaC commits"
                required
                error={shown ? problems.connectionId : undefined}
                data={availability.supportedConnections.map((c) => ({
                  value: c.publicId,
                  label: `${c.name} (${c.providerType} · ${c.state})`
                }))}
                value={connectionId || null}
                onChange={(v) => {
                  const next = v ?? "";
                  setConnectionId(next);
                  onSelectConnection?.(next);
                }}
              />
              <AppAutocomplete
                label="Owner or group"
                description="GitHub owner/org or GitLab group path"
                required
                error={shown ? problems.owner : undefined}
                disabled={loadingRemote}
                loading={loadingRemote}
                data={remoteOwners}
                value={owner}
                onChange={(v) => setOwner(v)}
              />
              <AppAutocomplete
                label="Repository name"
                description="Target infrastructure repository"
                required
                error={shown ? problems.name : undefined}
                disabled={!owner.trim()}
                data={remoteNames}
                value={name}
                onChange={(v) => setName(v)}
              />
              <AppSelect
                searchable
                label="Branch policy"
                description="Pull-request or direct commit policy"
                error={shown ? problems.branchPolicy : undefined}
                data={BRANCH_POLICIES.map((bp) => ({ value: bp, label: bp }))}
                value={branchPolicy}
                onChange={(v) => setBranchPolicy(v ?? "pr-only")}
              />
            </SimpleGrid>
            <Group justify="space-between" align="center" wrap="wrap" gap={8}>
              <Group gap={8} wrap="wrap">
                <Text size="xs" c="dimmed">Service ref: <Code>{IAC_SERVICE_REF}</Code></Text>
                <Text size="xs" c="dimmed">Purpose: <Code>{IAC_REQUIRED_PURPOSE}</Code></Text>
              </Group>
              <AppButton type="submit" intent="secondary" loading={busy} disabled={availability.activeConnections.length === 0}>
                Register IaC repository
              </AppButton>
            </Group>
          </Stack>
        </form>
      </Stack>
    </Paper>
  );
}
