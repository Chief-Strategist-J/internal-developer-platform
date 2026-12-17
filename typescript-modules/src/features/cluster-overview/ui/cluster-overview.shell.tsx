"use client";

import React, { useEffect, useMemo, useState } from "react";
import { Paper, Stack, Tabs } from "@mantine/core";
import { AppSelect } from "../../../shared/ui/inputs";
import { LabelWithHint } from "../../../shared/ui/info-hint";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { ClusterOverviewHttpAdapter } from "../adapter/cluster-overview.adapter";
import { CREATE_OPTION, DESCRIPTIONS, TABS, TEXT, type TabId } from "../constants/cluster-overview.constants";
import type { ClusterFocus, ListWire, NamespaceWire } from "../models/cluster-overview.model";
import { CreateNamespaceDialog } from "./cluster-overview.dialogs";
import { ManageTab } from "./cluster-management.tab";
import { DockerHostTab } from "./docker-host.tab";
import { FootprintTab } from "./cluster-overview.footprint";
import { useResource } from "./cluster-overview.resource";
import { ClusterTab, NetworkTab, VolumesTab, WorkloadsTab } from "./cluster-overview.tabs";

interface ShellProps { token: string; baseUrl: string; focus?: ClusterFocus | null; applications: React.ReactNode; onSignIn?: () => void }

/** Tabs load lazily: a panel mounts (and polls) only while it is the active tab. */
export function ClusterOverviewShell({ token, baseUrl, focus = null, applications, onSignIn }: ShellProps) {
  const api = useMemo(() => new ClusterOverviewHttpAdapter(baseUrl, token), [baseUrl, token]);
  const [tab, setTab] = useState<TabId>(focus ? "footprint" : "apps");
  const [namespace, setNamespace] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [version, setVersion] = useState(0);
  useEffect(() => { if (focus) setTab("footprint"); }, [focus]);
  const spaces = useResource<ListWire<NamespaceWire>>(() => (token ? api.namespaces() : Promise.resolve({ ok: true as const, data: { items: [] } })), false, `${token}|${version}`);
  const namespaces = spaces.data?.items ?? [];
  if (!token) return <SignInRequired title={TEXT.signIn} onSignIn={onSignIn ?? (() => undefined)} />;
  const common = { api, namespace, namespaces, version };
  return (
    <Paper withBorder p={16} w="100%">
      <Stack gap={16}>
        <AppSelect
          searchable clearable w={{ base: "100%", sm: 320 }} label={<LabelWithHint label={TEXT.namespaceLabel} hint={DESCRIPTIONS.namespaces} />}
          placeholder={TEXT.allNamespaces} value={namespace} nothingFoundMessage={TEXT.noNamespaces}
          data={[...namespaces.map((n) => ({ value: n.name, label: n.name })), { value: CREATE_OPTION, label: TEXT.createNamespaceOption }]}
          onChange={(value) => (value === CREATE_OPTION ? setCreating(true) : setNamespace(value))}
        />
        <Tabs value={tab} onChange={(v) => v && setTab(v as TabId)} keepMounted={false}>
          <Tabs.List className="portal-tabs-list" aria-label={DESCRIPTIONS.tabs}>{TABS.map((t) => <Tabs.Tab key={t.id} value={t.id}>{t.label}</Tabs.Tab>)}</Tabs.List>
          <Tabs.Panel value="apps" pt={16}>{applications}</Tabs.Panel>
          <Tabs.Panel value="cluster" pt={16}><ClusterTab {...common} /></Tabs.Panel>
          <Tabs.Panel value="network" pt={16}><NetworkTab {...common} /></Tabs.Panel>
          <Tabs.Panel value="volumes" pt={16}><VolumesTab {...common} /></Tabs.Panel>
          <Tabs.Panel value="workloads" pt={16}><WorkloadsTab {...common} /></Tabs.Panel>
          <Tabs.Panel value="footprint" pt={16}><FootprintTab {...common} focus={focus} /></Tabs.Panel>
          <Tabs.Panel value="manage" pt={16}><ManageTab baseUrl={baseUrl} token={token} /></Tabs.Panel>
          <Tabs.Panel value="docker" pt={16}><DockerHostTab baseUrl={baseUrl} token={token} /></Tabs.Panel>
        </Tabs>
      </Stack>
      <CreateNamespaceDialog api={api} opened={creating} onClose={() => setCreating(false)} onCreated={(name) => { setVersion((v) => v + 1); setNamespace(name); }} />
    </Paper>
  );
}
