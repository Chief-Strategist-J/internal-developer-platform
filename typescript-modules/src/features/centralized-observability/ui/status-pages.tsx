/**
 * Blueprint: manage status pages and their private links; any signed in user may view, admins change (the server decides).
 * Invariants: the link is built from this portal's origin and shown once; its token is never stored by the portal.
 */
"use client";

import { useCallback, useState } from "react";
import { Code, Group, Modal, Stack, Text, TextInput, Title } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { CARD_TEXT } from "../../../shared/constants/overview.constants";
import { EmptyState, ErrorState, ProblemAlert } from "../../../shared/ui/problem-alert";
import { pendingMark, useCardLoad, utcStamp } from "../../../shared/ui/watch-card";
import { createLink, deletePage, getPageView, listLinks, listPages, revokeLink, savePage } from "../adapter/status.adapter";
import { problemOf } from "../adapter/monitoring.adapter";
import { linkToken, type StatusComponent, type StatusPage, type StatusView } from "../models/status.model";
import { StatusViewBody } from "./status-view";

type Props = Readonly<{ token: string; baseUrl: string }>;
const BLANK: StatusComponent = { serviceName: "", alias: "" };

function useAction(after?: () => void) {
  const [failed, setFailed] = useState<unknown>();
  const run = async (work: () => Promise<unknown>) => {
    setFailed(undefined);
    try {
      await work();
      after?.();
    } catch (e) {
      setFailed(e);
    }
  };
  return { failed, run };
}

function PageForm({ current, onSave, onDone }: Readonly<{ current?: StatusPage; onSave: (page: Pick<StatusPage, "name" | "components">) => Promise<unknown>; onDone: () => void }>) {
  const [name, setName] = useState(current?.name ?? "");
  const [components, setComponents] = useState<readonly StatusComponent[]>(current?.components ?? [BLANK]);
  const { failed, run } = useAction(onDone);
  const change = (index: number, next: Partial<StatusComponent>) => setComponents(components.map((c, i) => (i === index ? { ...c, ...next } : c)));
  return (
    <form onSubmit={(e) => { e.preventDefault(); void run(() => onSave({ name: name.trim(), components })); }}>
      <Stack gap={8}>
        <TextInput label="Page name" required value={name} onChange={(e) => setName(e.currentTarget.value)} />
        {components.map((c, i) => (
          <Group key={i} grow>
            <TextInput label="Service name" required value={c.serviceName} onChange={(e) => change(i, { serviceName: e.currentTarget.value })} />
            <TextInput label="Public name" required value={c.alias} onChange={(e) => change(i, { alias: e.currentTarget.value })} />
          </Group>
        ))}
        {failed !== undefined && <ProblemAlert problem={problemOf(failed)} />}
        <Group justify="space-between">
          <AppButton compact intent="secondary" onClick={() => setComponents([...components, BLANK])}>Add service</AppButton>
          <AppButton compact type="submit">Save page</AppButton>
        </Group>
      </Stack>
    </form>
  );
}

function Links({ token, baseUrl, pageId }: Props & Readonly<{ pageId: string }>) {
  const links = useCardLoad(["status-pages:1", baseUrl, token, pageId].join("|"), useCallback(() => listLinks(baseUrl, token, pageId), [baseUrl, token, pageId]));
  const [expires, setExpires] = useState("");
  const [url, setUrl] = useState("");
  const { failed, run } = useAction();
  const create = () => run(async () => {
    const secret = linkToken();
    const expiresAt = new Date(expires).toISOString();
    await links.mutate((list) => {
      const row = { id: "pending", expiresAt, revokedAt: null, pending: CARD_TEXT.saving };
      return [...list, row];
    }, () => createLink(baseUrl, token, pageId, { expiresAt, token: secret }));
    setUrl(`${window.location.origin}/status#${secret}`);
  });
  return (
    <Stack gap={8}>
      <Title order={4} fw={500}>Private links</Title>
      {links.error && <ErrorState problem={links.error} onRetry={links.reload} />}
      {links.data?.length === 0 && <EmptyState message={CARD_TEXT.noneYet("private links")} />}
      {(links.data ?? []).map((l) => (
        <Group key={l.id} justify="space-between">
          <Text size="sm">{pendingMark(l) ?? (l.revokedAt ? "Revoked" : `Expires ${utcStamp(l.expiresAt)}`)}</Text>
          {!l.revokedAt && !pendingMark(l) && <AppButton compact intent="secondary" confirmMessage="Anyone holding this link loses access at once." confirmLabel="Revoke" onClick={() => void run(() => links.mutate((list) => list.map((x) => (x.id === l.id ? { ...x, pending: CARD_TEXT.removing } : x)), () => revokeLink(baseUrl, token, pageId, l.id)))}>Revoke</AppButton>}
        </Group>
      ))}
      <form onSubmit={(e) => { e.preventDefault(); void create(); }}>
        <Group align="flex-end">
          <TextInput type="datetime-local" label="Link expires" required value={expires} onChange={(e) => setExpires(e.currentTarget.value)} />
          <AppButton compact type="submit">Create link</AppButton>
        </Group>
      </form>
      {url && <Stack gap={2}><Text size="sm">Copy it now; it is not shown again.</Text><Code block>{url}</Code></Stack>}
      {failed !== undefined && <ProblemAlert problem={problemOf(failed)} />}
    </Stack>
  );
}

export function StatusPagesDialog({ token, baseUrl, onClose }: Props & Readonly<{ onClose: () => void }>) {
  const pages = useCardLoad(["status-pages:2", baseUrl, token].join("|"), useCallback(() => listPages(baseUrl, token), [baseUrl, token]));
  const [editing, setEditing] = useState<StatusPage | "new">();
  const [view, setView] = useState<{ page: StatusPage; data: StatusView }>();
  const { failed, run } = useAction();
  const save = (current: StatusPage | undefined) => (body: Pick<StatusPage, "name" | "components">) => pages.mutate((list) => {
    const row = { ...body, id: current?.id ?? "pending", version: current?.version ?? 0, pending: CARD_TEXT.saving };
    return current ? list.map((p) => (p.id === current.id ? row : p)) : [...list, row];
  }, () => savePage(baseUrl, token, body, current));
  return (
    <Modal opened onClose={onClose} title="Status pages" size="lg">
      <Stack gap={16}>
        {pages.error && <ErrorState problem={pages.error} onRetry={pages.reload} />}
        {pages.data?.length === 0 && <EmptyState message={CARD_TEXT.noneYet("status pages")} action={{ label: "New page", onClick: () => { setView(undefined); setEditing("new"); } }} />}
        {(pages.data ?? []).map((p) => (
          <Group key={p.id} justify="space-between">
            <Text size="sm" fw={600}>{pendingMark(p) ? `${p.name} (${pendingMark(p)})` : p.name}</Text>
            {!pendingMark(p) && <Group gap={8}>
              <AppButton compact intent="secondary" aria-label={`View ${p.name}`} onClick={() => { setEditing(undefined); void run(async () => setView({ page: p, data: await getPageView(baseUrl, token, p.id) })); }}>View</AppButton>
              <AppButton compact intent="secondary" aria-label={`Edit ${p.name}`} onClick={() => { setView(undefined); setEditing(p); }}>Edit</AppButton>
              <AppButton compact intent="secondary" aria-label={`Delete ${p.name}`} confirmMessage={`Delete the status page ${p.name} and its links.`} confirmLabel="Delete" onClick={() => { setView(undefined); setEditing(undefined); void run(() => pages.mutate((list) => list.filter((x) => x.id !== p.id), () => deletePage(baseUrl, token, p))); }}>Delete</AppButton>
            </Group>}
          </Group>
        ))}
        {failed !== undefined && <ProblemAlert problem={problemOf(failed)} />}
        <Group><AppButton compact onClick={() => { setView(undefined); setEditing("new"); }}>New page</AppButton></Group>
        {editing && <PageForm key={editing === "new" ? "new" : editing.id} {...(editing === "new" ? {} : { current: editing })} onSave={save(editing === "new" ? undefined : editing)} onDone={() => setEditing(undefined)} />}
        {view && <><StatusViewBody view={view.data} /><Links key={view.page.id} token={token} baseUrl={baseUrl} pageId={view.page.id} /></>}
      </Stack>
    </Modal>
  );
}
