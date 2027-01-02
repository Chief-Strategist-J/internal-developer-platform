"use client";

import React, { useEffect, useMemo, useState } from "react";
import { Badge, Group, Paper, Stack, Tabs, Text } from "@mantine/core";
import { IconActivity, IconApps, IconDatabase, IconGauge, IconMapPin, IconNetwork, IconServer2, IconSettings } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSegmentedControl, AppSelect } from "../../../shared/ui/inputs";
import { LabelWithHint } from "../../../shared/ui/info-hint";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { SelfServiceProvisioningHttpAdapter } from "../../self-service-provisioning/adapter/self-service-provisioning.adapter";
import { ClusterManagementHttpAdapter } from "../adapter/cluster-management.adapter";
import { ClusterOverviewHttpAdapter } from "../adapter/cluster-overview.adapter";
import { CLUSTER_DEFAULT_ID } from "../constants/cluster-management.constants";
import {
  CREATE_OPTION, DESCRIPTIONS, KUBERNETES_TABS, RUNTIME_MODES, TEXT,
  type KubernetesTabId, type RuntimeMode, type TabId
} from "../constants/cluster-overview.constants";
import type { ClusterFocus, ListWire, NamespaceWire } from "../models/cluster-overview.model";
import { RegisterClusterDialog } from "./cluster-management.forms";
import { ManageTab } from "./cluster-management.tab";
import { CreateNamespaceDialog } from "./cluster-overview.dialogs";
import { CapacityTab } from "./cluster-capacity.tab";
import { FootprintTab } from "./cluster-overview.footprint";
import { useResource } from "./cluster-overview.resource";
import { ClusterTab, NetworkTab, VolumesTab, WorkloadsTab } from "./cluster-overview.tabs";
import { DockerHostTab } from "./docker-host.tab";

interface ShellProps {
  token: string;
  baseUrl: string;
  focus?: ClusterFocus | null;
  applications: React.ReactNode;
  onSignIn?: () => void;
  initialRuntime?: RuntimeMode;
  initialTab?: TabId;
}

function resolveInitialRuntime(focus: ClusterFocus | null, initialRuntime: RuntimeMode | undefined, initialTab: TabId | undefined): RuntimeMode {
  if (focus) return "kubernetes";
  if (initialTab === "docker") return "docker";
  return initialRuntime ?? "kubernetes";
}

function resolveInitialTab(focus: ClusterFocus | null, initialTab: TabId | undefined): KubernetesTabId {
  if (focus) return "footprint";
  if (initialTab && initialTab !== "docker") return initialTab;
  return "apps";
}

const KUBERNETES_TAB_ICONS: Record<KubernetesTabId, React.ReactNode> = {
  apps: <IconApps size={18} aria-hidden="true" />,
  cluster: <IconServer2 size={18} aria-hidden="true" />,
  workloads: <IconActivity size={18} aria-hidden="true" />,
  network: <IconNetwork size={18} aria-hidden="true" />,
  volumes: <IconDatabase size={18} aria-hidden="true" />,
  footprint: <IconMapPin size={18} aria-hidden="true" />,
  capacity: <IconGauge size={18} aria-hidden="true" />,
  manage: <IconSettings size={18} aria-hidden="true" />
};

/** Tabs load lazily: a panel mounts (and polls) only while it is the active tab. */
export function ClusterOverviewShell({ token, baseUrl, focus = null, applications, onSignIn, initialRuntime, initialTab }: ShellProps) {
  const api = useMemo(() => new ClusterOverviewHttpAdapter(baseUrl, token), [baseUrl, token]);
  const managementApi = useMemo(() => new ClusterManagementHttpAdapter(baseUrl, token, CLUSTER_DEFAULT_ID), [baseUrl, token]);
  const ssp = useMemo(() => new SelfServiceProvisioningHttpAdapter(baseUrl), [baseUrl]);
  const [runtime, setRuntime] = useState<RuntimeMode>(() => resolveInitialRuntime(focus, initialRuntime, initialTab));
  const [tab, setTab] = useState<KubernetesTabId>(() => resolveInitialTab(focus, initialTab));
  const [manageSubtab, setManageSubtab] = useState<string | undefined>(undefined);
  const [namespace, setNamespace] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [registering, setRegistering] = useState(false);
  const [version, setVersion] = useState(0);

  useEffect(() => {
    if (focus) {
      setRuntime("kubernetes");
      setTab("footprint");
    }
  }, [focus]);

  const spaces = useResource<ListWire<NamespaceWire>>(
    () => (token && runtime === "kubernetes" ? api.namespaces() : Promise.resolve({ ok: true as const, data: { items: [] } })),
    false,
    `${token}|${runtime}|${version}`
  );
  const namespaces = spaces.data?.items ?? [];

  if (!token) return <SignInRequired title={TEXT.signIn} onSignIn={onSignIn ?? (() => undefined)} />;

  const common = { api, managementApi, namespace, namespaces, version };
  const handleSelectTab = (nextTab: TabId) => {
    if (nextTab === "docker") {
      setRuntime("docker");
      return;
    }
    setRuntime("kubernetes");
    setTab(nextTab);
  };
  const handleOpenManage = (subtab?: string) => {
    setRuntime("kubernetes");
    setTab("manage");
    setManageSubtab(subtab);
  };

  return (
    <Paper withBorder p={UI_SPACE.lg} w="100%" bg="var(--bg-surface)">
      <Stack gap={UI_SPACE.lg}>
        <Group
          justify="space-between"
          align="center"
          wrap="wrap"
          gap={UI_SPACE.sm}
          pb={UI_SPACE.lg}
          style={{ borderBottom: "1px solid var(--border-subtle)" }}
        >
          <Stack gap={UI_SPACE.sm}>
            <Badge size="sm" radius="sm" variant="light" color={runtime === "kubernetes" ? THEME_STATUS_COLOR.active : "sand"} w="fit-content">
              {runtime === "kubernetes" ? TEXT.breadcrumbKubernetes : TEXT.breadcrumbDocker}
            </Badge>
            <AppSegmentedControl
              aria-label={TEXT.runtimeSwitcherLabel}
              value={runtime}
              onChange={(value) => setRuntime(value as RuntimeMode)}
              data={RUNTIME_MODES.map((mode) => ({ value: mode.value, label: mode.label }))}
            />
          </Stack>
          <AppButton intent="primary" onClick={() => setRegistering(true)}>
            {TEXT.createRegisterCluster}
          </AppButton>
        </Group>

        {runtime === "kubernetes" ? (
          <>
            <AppSelect
              searchable clearable w={{ base: "100%", sm: 320 }}
              label={<LabelWithHint label={TEXT.namespaceLabel} hint={DESCRIPTIONS.namespaces} />}
              placeholder={TEXT.allNamespaces} value={namespace} nothingFoundMessage={TEXT.noNamespaces}
              data={[...namespaces.map((n) => ({ value: n.name, label: n.name })), { value: CREATE_OPTION, label: TEXT.createNamespaceOption }]}
              onChange={(value) => (value === CREATE_OPTION ? setCreating(true) : setNamespace(value))}
            />
            <Tabs orientation="vertical" variant="pills" className="connector-tabs" value={tab} onChange={(v) => v && handleSelectTab(v as TabId)} keepMounted={false}>
              <Tabs.List className="connector-rail" aria-label={DESCRIPTIONS.tabs}>
                {KUBERNETES_TABS.map((t) => (
                  <Tabs.Tab key={t.id} value={t.id} leftSection={KUBERNETES_TAB_ICONS[t.id]}>
                    <Stack gap={1} miw={0}>
                      <Text size="sm" fw={600} lh={1.3} truncate>{t.label}</Text>
                    </Stack>
                  </Tabs.Tab>
                ))}
              </Tabs.List>
              <Tabs.Panel value="apps" miw={0}>{applications}</Tabs.Panel>
              <Tabs.Panel value="cluster" miw={0}><ClusterTab {...common} /></Tabs.Panel>
              <Tabs.Panel value="workloads" miw={0}><WorkloadsTab {...common} /></Tabs.Panel>
              <Tabs.Panel value="network" miw={0}><NetworkTab {...common} /></Tabs.Panel>
              <Tabs.Panel value="volumes" miw={0}><VolumesTab {...common} /></Tabs.Panel>
              <Tabs.Panel value="footprint" miw={0}><FootprintTab {...common} focus={focus} /></Tabs.Panel>
              <Tabs.Panel value="capacity" miw={0}><CapacityTab api={managementApi} version={version} /></Tabs.Panel>
              <Tabs.Panel value="manage" miw={0}>
                <ManageTab baseUrl={baseUrl} token={token} initialSubtab={manageSubtab} refreshVersion={version} onSelectTab={handleSelectTab} onOpenManage={handleOpenManage} />
              </Tabs.Panel>
            </Tabs>
          </>
        ) : (
          <Stack gap={UI_SPACE.lg}>
            <SectionHeader
              title={TEXT.dockerRuntimeTitle}
              subtitle={TEXT.dockerRuntimeSubtitle}
              badge={<Badge size="sm" radius="md" variant="light" color="sand">{TEXT.dockerRuntimeBadge}</Badge>}
            />
            <DockerHostTab baseUrl={baseUrl} token={token} />
          </Stack>
        )}
      </Stack>
      <CreateNamespaceDialog api={api} opened={creating} onClose={() => setCreating(false)} onCreated={(name) => { setVersion((v) => v + 1); setNamespace(name); }} />
      <RegisterClusterDialog ssp={ssp} token={token} opened={registering} onClose={() => setRegistering(false)} onDone={() => setVersion((v) => v + 1)} />
    </Paper>
  );
}
