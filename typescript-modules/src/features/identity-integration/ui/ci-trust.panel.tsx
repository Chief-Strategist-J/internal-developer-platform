"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { Badge, Code, Group, Paper, Stack, Table, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert, ProblemAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { useBackendList } from "../../../shared/use-backend-list";
import { IdentityIntegrationHttpAdapter, type CiTrust, type SourceRepository } from "../adapter/identity-integration.adapter";

const EMPTY = { serviceName: "", environment: "", repositoryId: "", ownerIdCondition: "", refs: "" };
const OWNER_ID_LABEL = "Owner ID condition";
const OWNER_ID_HELP = "The numeric ID the git provider gives the repository owner. It is filled in once an approval for the same owner exists.";

/** The owner ID already approved for another repository of the same owner. */
function knownOwnerId(repositoryId: string, trusts: readonly CiTrust[], repositories: readonly SourceRepository[]): string {
  const ownerOf = (id: string) => repositories.find((r) => r.repositoryId === id)?.owner;
  const owner = ownerOf(repositoryId);
  if (!owner) return "";
  return trusts.find((t) => t.status === "APPROVED" && t.ownerIdCondition && ownerOf(t.repositoryId) === owner)?.ownerIdCondition ?? "";
}

function useCiTrusts(api: IdentityIntegrationHttpAdapter, token: string) {
  const [rows, setRows] = useState<readonly CiTrust[]>([]);
  const [repositories, setRepositories] = useState<readonly SourceRepository[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const loadTrusts = useCallback(async () => {
    const listed = await api.listCiTrusts(token);
    if (listed.success) setRows(listed.data);
    else setNotice({ ok: false, text: listed.error.message });
    setLoaded(listed.success);
  }, [api, token]);
  useEffect(() => {
    if (!token) return;
    void loadTrusts();
    void api.listRepositories(token).then((repos) => {
      if (repos.success) setRepositories(repos.data);
      else setNotice({ ok: false, text: repos.error.message });
    });
  }, [api, token, loadTrusts]);

  const run = async (action: () => Promise<{ success: boolean; error?: Error }>, done: string) => {
    setBusy(true);
    const res = await action();
    setNotice(res.success ? { ok: true, text: done } : { ok: false, text: res.error?.message ?? "Request failed" });
    await loadTrusts();
    setBusy(false);
    return res.success;
  };
  const repositoryName = (id: string) => repositories.find((r) => r.repositoryId === id)?.name ?? id;
  return { rows, repositories, loaded, notice, setNotice, busy, run, repositoryName };
}

/**
 * Shown where a deploy happens: if the repository is not approved for this service and environment,
 * it is approved in one confirmed click. Renders nothing when the approval already exists.
 */
export function RepositoryApproval({ token, serviceName, environment, repositoryId, onApproved }: Readonly<{ token: string; serviceName: string; environment: string; repositoryId: string; onApproved?: () => void }>) {
  // Same-origin API, as in the app shell.
  const api = useMemo(() => new IdentityIntegrationHttpAdapter(""), []);
  const { rows, repositories, loaded, notice, setNotice, busy, run, repositoryName } = useCiTrusts(api, token);
  const [typed, setTyped] = useState<string | null>(null);
  useEffect(() => { setTyped(null); setNotice(null); }, [serviceName, environment, repositoryId, setNotice]);

  const matches = (t: CiTrust) => t.serviceName === serviceName && t.environment === environment && t.repositoryId === repositoryId;
  const approved = rows.some((t) => matches(t) && t.status === "APPROVED");
  const pending = rows.find((t) => matches(t) && t.status === "PENDING_APPROVAL");
  const ownerId = typed ?? knownOwnerId(repositoryId, rows, repositories);

  const approve = async () => {
    const ok = await run(async () => {
      let target = pending;
      if (!target) {
        const branch = repositories.find((r) => r.repositoryId === repositoryId)?.defaultBranch;
        const added = await api.addCiTrust(token, { serviceName, environment, repositoryId, ownerIdCondition: ownerId.trim(), protectedRefs: branch ? [branch] : [] });
        if (!added.success) return added;
        // The create response does not carry the stored version, so read it back.
        const listed = await api.listCiTrusts(token);
        if (!listed.success) return listed;
        target = listed.data.find((t) => matches(t) && t.status === "PENDING_APPROVAL");
        if (!target) return { success: false, error: new Error("The approval was added but could not be read back. Approve it under Identity, Repository approvals.") };
      }
      return api.approveCiTrust(token, target.id, target.version);
    }, "Repository approved. You can deploy now.");
    if (ok) onApproved?.();
  };

  if (!token) return null;
  return (
    <>
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      {loaded && !approved && (
        <ProblemAlert
          severity="warning"
          problem={{ title: "This repository is not approved to deploy here", detail: `Builds from ${repositoryName(repositoryId)} to ${serviceName} in ${environment} are blocked until it is approved.` }}
          actions={
            <Group justify="flex-end" align="flex-end" wrap="wrap" gap={8}>
              {!pending && <AppTextInput label={OWNER_ID_LABEL} description={OWNER_ID_HELP} required value={ownerId} onChange={(e) => setTyped(e.currentTarget.value)} />}
              <AppButton loading={busy} disabled={!pending && !ownerId.trim()} confirmTitle="Approve repository" confirmMessage={`Let ${repositoryName(repositoryId)} deploy ${serviceName} to ${environment}?`} confirmLabel="Approve" onClick={() => void approve()}>Approve repository</AppButton>
            </Group>
          }
        />
      )}
    </>
  );
}

export function CiTrustPanel({ api, token, baseUrl }: { api: IdentityIntegrationHttpAdapter; token: string; baseUrl: string }) {
  const { rows, repositories, notice, setNotice, busy, run, repositoryName } = useCiTrusts(api, token);
  const [draft, setDraft] = useState(EMPTY);
  const services = useBackendList("services", token, baseUrl);
  const environments = useBackendList("environments", token, baseUrl);
  const set = (patch: Partial<typeof EMPTY>) => setDraft((d) => ({ ...d, ...patch }));
  // Picking a repository fills what is already known about it.
  const pickRepository = (repositoryId: string) => {
    const repository = repositories.find((r) => r.repositoryId === repositoryId);
    const service = services.options.find((o) => o.value === repository?.serviceRef)?.value;
    setDraft((d) => ({
      ...d,
      repositoryId,
      serviceName: d.serviceName || (service ?? ""),
      ownerIdCondition: knownOwnerId(repositoryId, rows, repositories),
      refs: repository?.defaultBranch ?? ""
    }));
  };

  const add = async (e: React.FormEvent) => {
    e.preventDefault();
    const protectedRefs = draft.refs.split(",").map((r) => r.trim()).filter(Boolean);
    const { refs: _refs, ...input } = draft;
    if (await run(() => api.addCiTrust(token, { ...input, protectedRefs }), "Added. It takes effect once approved.")) setDraft(EMPTY);
  };

  return (
    <Stack gap={16}>
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      <Paper withBorder p={16}>
        <form onSubmit={(e) => void add(e)}>
          <Stack gap={8}>
            <SectionHeader title="Allow a repository to deploy" subtitle="A build from a repository is blocked until its service and environment are approved here." />
            {repositories.length === 0 && <Text size="sm" c="dimmed">No repository is registered yet. Register one under Source control first.</Text>}
            <AppSelect label="Service" required searchable data={[...services.options]} value={draft.serviceName || null} onChange={(v) => set({ serviceName: v ?? "" })} />
            <AppSelect label="Environment" required searchable data={[...environments.options]} value={draft.environment || null} onChange={(v) => set({ environment: v ?? "" })} />
            <AppSelect label="Repository" required searchable data={repositories.map((r) => ({ value: r.repositoryId, label: `${r.owner}/${r.name}` }))} value={draft.repositoryId || null} onChange={(v) => pickRepository(v ?? "")} />
            <AppTextInput label={OWNER_ID_LABEL} description={OWNER_ID_HELP} required value={draft.ownerIdCondition} onChange={(e) => set({ ownerIdCondition: e.currentTarget.value })} />
            <AppTextInput label="Protected branches (comma separated)" value={draft.refs} onChange={(e) => set({ refs: e.currentTarget.value })} />
            <Group justify="flex-end"><AppButton type="submit" loading={busy} disabled={!draft.serviceName || !draft.environment || !draft.repositoryId || !draft.ownerIdCondition.trim()}>Add</AppButton></Group>
          </Stack>
        </form>
      </Paper>
      <Paper withBorder p={16}>
        <Stack gap={8}>
          <SectionHeader title="Repository approvals" count={rows.length} />
          {rows.length === 0 && <Text size="sm" c="dimmed">No repository is approved yet.</Text>}
          {rows.length > 0 && (
            <Table.ScrollContainer minWidth={640}>
              <Table>
                <Table.Thead><Table.Tr><Table.Th>Service</Table.Th><Table.Th>Environment</Table.Th><Table.Th>Repository</Table.Th><Table.Th>Status</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr></Table.Thead>
                <Table.Tbody>
                  {rows.map((t) => (
                    <Table.Tr key={t.id}>
                      <Table.Td>{t.serviceName}</Table.Td>
                      <Table.Td>{t.environment}</Table.Td>
                      <Table.Td><Code>{repositoryName(t.repositoryId)}</Code></Table.Td>
                      <Table.Td><Badge size="xs" color={t.status === "APPROVED" ? "green" : "yellow"}>{t.status.replaceAll("_", " ")}</Badge></Table.Td>
                      <Table.Td ta="right">
                        <Group gap={8} justify="flex-end" wrap="nowrap">
                          {t.status === "PENDING_APPROVAL" && (
                            <AppButton compact intent="secondary" loading={busy} confirmTitle="Approve repository" confirmMessage={`Let ${repositoryName(t.repositoryId)} deploy ${t.serviceName} to ${t.environment}?`} confirmLabel="Approve" onClick={() => void run(() => api.approveCiTrust(token, t.id, t.version), "Approved. Deploy again.")}>Approve</AppButton>
                          )}
                          <AppButton compact intent="danger" loading={busy} confirmTitle="Remove approval" confirmMessage={`Block ${repositoryName(t.repositoryId)} from deploying ${t.serviceName}?`} confirmLabel="Remove" onClick={() => void run(() => api.removeCiTrust(token, t.id, t.version), "Removed.")}>Remove</AppButton>
                        </Group>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          )}
        </Stack>
      </Paper>
    </Stack>
  );
}
