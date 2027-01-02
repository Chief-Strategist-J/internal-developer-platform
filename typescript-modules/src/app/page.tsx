"use client";

import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Anchor, AppShell, Badge, Box, Burger, Divider, Flex, Group, Kbd, NavLink, ScrollArea, Stack, Text, ThemeIcon, Tooltip, useComputedColorScheme, useMantineColorScheme, Tabs } from "@mantine/core";
import { useDisclosure, useLocalStorage } from "@mantine/hooks";
import { IconActivity, IconCloud, IconCoin, IconCpu, IconDatabase, IconGavel, IconLayoutSidebarLeftCollapse, IconLayoutSidebarLeftExpand, IconMoon, IconRocket, IconSearch, IconServer, IconShieldLock, IconSitemap, IconStack2, IconSun, IconUrgent, IconUsers } from "@tabler/icons-react";
import { AutomatedRollbackHttpAdapter, AutomatedRollbackViewComponent } from "../features/automated-rollback/index";
import { authHeaders } from "../shared/utils.live";
import { readyRunOptions } from "./run-options";
import { ClusterOverviewView, DockerHostConnectionsPanel, type ClusterFocus } from "../features/cluster-overview/index";
import { ConnectorsViewComponent } from "../features/infrastructure-as-code/index";
import { ServerConnections, ServerDeploymentsView, ServerObservabilityPanel } from "../features/server-deployment/index";
import { buildDeliveryInfraConsoles } from "../features/delivery-infra.consoles";
import { QuickDeployView } from "../features/quick-deploy";
import { ConnectionsView, LogExplorerView } from "../features/centralized-observability";
import { ActiveIncidentsCard, OncallCard } from "../features/incident-management";
import { ErrorBudgetCard } from "../features/slo-management";
import { MeshViewComponent } from "../features/mesh/index";
import { DeployedNow } from "../features/deployment-orchestrator";
import { nextPollDelayMs, pollDecision } from "../features/deployment-orchestrator/models/deployment-orchestrator.model";
import { DeploymentOrchestratorController, DeploymentOrchestratorHttpAdapter, DeploymentOrchestratorState, DeploymentOrchestratorViewComponent } from "../features/deployment-orchestrator/index";
import { RoleBasedAccessControlController, RoleBasedAccessControlHttpAdapter, RoleBasedAccessControlState, RoleBasedAccessControlViewComponent } from "../features/role-based-access-control/index";
import { SecretsManagementHttpAdapter, SecretsManagementViewComponent } from "../features/secrets-management/index";
import { buildSecurityOpsConsoles } from "../features/security-ops.consoles";
import { ServiceCatalogController, ServiceCatalogHttpAdapter, ServiceCatalogState, ServiceCatalogViewComponent } from "../features/service-catalog/index";
import { onRouterTransition, recordClientError, tracedFetch } from "../infra/observability/instrument/browser";
import { SourceControlConnectionsPanel, SourceControlHttpAdapter, SourceControlIntegrationViewComponent, type SecretRefsPort } from "../features/source-control-integration/index";
import { AppActionIcon, AppButton } from "../shared/ui/action-button";
import { DevTools } from "../shared/ui/dev-tools";
import { FeaturePage } from "../shared/ui/feature-page";
import { OVERVIEWS } from "./overviews";
import { AppTextInput } from "../shared/ui/inputs";
import { LiveData } from "../shared/ui/live-data";
import type { DataSource } from "../shared/ui/live-data";
import { FeatureBoundary } from "../shared/ui/render-error";
import { RefDataProvider } from "../shared/ui/ref-input";
import { ClusterFormProvider } from "../shared/ui/cluster-select";
import { RegisterClusterDialog } from "../features/cluster-overview/ui/cluster-management.forms";
import { SelfServiceProvisioningHttpAdapter } from "../features/self-service-provisioning/adapter/self-service-provisioning.adapter";
import { SettingsPanel } from "../shared/ui/settings-panel";
import { ConnectGitHub } from "./connect-github";
import { ConnectInfra } from "./connect-infra";
import { FeatureStatus, FeatureStatusBadge, useFeatureChecks } from "./feature-status";
import { FeatureDef, FEATURES, settingSpecs } from "./flows";
import { MasterDataPage } from "./master-data";
import { buildNetworkConsoles, createNetworkApps, NETWORK_NAV } from "./network-consoles";
import { observe } from "./observe";
import { jwtExpiryMs, nextSession, providerStep, renewDelayMs, RENEW_EARLY_MS, RENEW_URL, type Session, NOTICE_KEY, SESSION_KEY } from "./session";
import { OIDC_CONSTANTS } from "../shared/constants/system.constants";
import { BuildWorkflowProposalAction } from "./build-workflow-proposal";
import { SourcePicker } from "./source-picker";
import { AuthNotice } from "./auth-notice";
import { CommandPalette } from "./command-palette";
import { Welcome } from "./welcome";
import { StrategyPicker } from "./strategy-picker";
import { FEATURE_SOURCES } from "./sources";
import { OverviewTabs } from "./overview-tabs";

const ROLLBACK = "automated-rollback";
const MASTER = "master-data";
const CLUSTER = "cluster-overview";
const CONNECTORS = "connectors";
const NO_SOURCES: readonly DataSource[] = [];

function savedSession(): Session | null {
  const saved = window.localStorage.getItem(SESSION_KEY);
  if (!saved) return null;
  try {
    const session = JSON.parse(saved) as Session;
    // WHY: a session saved by an earlier version holds the real token; remove it and sign in again.
    if (!session.token.endsWith(`.${OIDC_CONSTANTS.PAGE_TOKEN_MARK}`)) throw new Error("stale session");
    return { ...session, until: jwtExpiryMs(session.token, session.until) };
  } catch {
    window.localStorage.removeItem(SESSION_KEY);
    return null;
  }
}
const LISTED = FEATURES.map((f) => ({ id: f.id, name: f.name, category: f.category, planned: Boolean(f.planned) }));
const DELIVERY_ITEMS = LISTED.filter((f) => f.category === "Delivery");
const NAV = [
  ...DELIVERY_ITEMS.slice(0, 2),
  { id: ROLLBACK, name: "Rollback", category: "Delivery", planned: false },
  ...DELIVERY_ITEMS.slice(2),
  ...LISTED.filter((f) => f.category !== "Delivery"),
  ...NETWORK_NAV,
  { id: CONNECTORS, name: "Connectors", category: "Infrastructure", planned: false },
  { id: MASTER, name: "Master data", category: "Administration", planned: false }
];
const CATEGORIES = [...new Set(NAV.map((f) => f.category))];
const LINKS: ReadonlyArray<[string, string]> = [["API health", "/healthz"]];

const CATEGORY_ICONS: Record<string, typeof IconRocket> = {
  "Delivery": IconRocket, "Environments": IconStack2, "Infrastructure": IconCloud, "Compute & Scaling": IconCpu, "Resilience": IconServer,
  "Security": IconShieldLock, "Developer Experience": IconUsers, "Financial Operations": IconCoin, "Governance": IconGavel, "Observability": IconActivity, "Site Reliability Engineering": IconUrgent, "Administration": IconDatabase
};

function CategoryIcon({ category, active = false }: { category: string; active?: boolean }) {
  const Icon = CATEGORY_ICONS[category] ?? IconRocket;
  return <Icon size={16} stroke={1.75} style={{ color: active ? "var(--color-primary)" : "var(--text-muted)", flexShrink: 0 }} aria-hidden="true" />;
}

function StaticFeature({ def, console: consoleView, token, onSignIn, open, deepLink }: { def: FeatureDef; console: React.ReactNode; token: string; onSignIn: () => void; open: (featureId: string) => void; deepLink?: boolean }) {
  const hasScmParams = typeof window !== "undefined" && /(?:^|[?&])scm(Tab|Conn|Repo|Branch|Sha|Run|Job)=/.test(window.location.search);
  const hasConsole = Boolean(consoleView);
  const Overview = OVERVIEWS[def.id];
  const firstTab = Overview && !hasScmParams && !deepLink ? "overview" : hasConsole || hasScmParams ? "console" : "flow";
  const [tab, setTab] = useState(firstTab);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    setTab(firstTab);
    setNotice(null);
  }, [def.id, firstTab]);

  const specs = useMemo(() => settingSpecs(def), [def]);
  const [saved, setSaved] = useLocalStorage<Record<string, string | number | string[]>>({ key: `idp-settings-${def.id}`, defaultValue: {} });
  const stored = { version: 0, settings: Object.fromEntries(Object.entries(saved).map(([key, value]) => [key, { value, source: "tenant" as const }])) };
  const sources = FEATURE_SOURCES[def.id] ?? NO_SOURCES;
  const unset = specs.filter((s) => !String(saved[s.key] ?? s.fallback)).length;
  const { checks, loading, reload } = useFeatureChecks(Boolean(def.planned), sources, token);
  return (
    <FeaturePage
      featureId={def.id}
      flowVisible={!def.noCreateRun}
      token={token}
      console={consoleView}
      overview={Overview && <Overview token={token} baseUrl="" open={(id) => (id === def.id ? setTab(hasConsole ? "console" : "flow") : open(id))} />}
      history={<LiveData sources={sources} token={token} onSignIn={onSignIn} />}
      status={<FeatureStatus key={def.id} name={def.name} planned={Boolean(def.planned)} sources={sources} token={token} unset={unset} hasConsole={hasConsole} hasFlow={!def.noCreateRun} goTo={setTab} onSignIn={onSignIn} checks={checks} loading={loading} onReload={reload} />}
      crumb={`${def.category} / ${def.name}`}
      title={def.name}
      subtitle={def.summary}
      badges={<FeatureStatusBadge planned={Boolean(def.planned)} token={token} loading={loading} checks={checks} sourcesCount={sources.length} unset={unset} />}
      specs={specs}
      settings={<SettingsPanel specs={specs} live={stored} note="Saved in this browser only: this feature has no settings API yet, so the platform does not use these values." onSave={async (changes) => { setSaved({ ...saved, ...(changes as typeof saved) }); setNotice({ ok: true, text: "Saved in this browser." }); return true; }} />}
      notice={notice}
      tab={tab}
      onTab={setTab}
      onSignIn={onSignIn}
    />
  );
}

export default function DeveloperPortalPage() {
  const [, setTick] = useState(0);
  const [selected, setSelected] = useState(NAV[0]!.id);
  const [k8sFocus, setK8sFocus] = useState<ClusterFocus | null>(null);
  const [query, setQuery] = useState("");
  const [menuOpen, menu] = useDisclosure(false);
  const [navCollapsed, setNavCollapsed] = useLocalStorage<boolean>({ key: "idp-nav-collapsed", defaultValue: false });
  const [cmdkOpen, setCmdkOpen] = useState(false);
  const rail = navCollapsed && !menuOpen;
  // WHY: a new object after every attempt, so a kept session gets its next timer.
  const [renewal, setRenewal] = useState<{ until: number } | null>(null);
  // WHY: bumped when a session ends, so nothing loaded for it outlives it.
  const [epoch, setEpoch] = useState(0);
  const [hydrated, setHydrated] = useState(false);
  useEffect(() => { setHydrated(true); }, []);
  const searchBoxRef = useRef<HTMLDivElement>(null);
  const { setColorScheme } = useMantineColorScheme();
  const scheme = useComputedColorScheme("light", { getInitialValueInEffect: true });
  const backendUrl = "";

  const [deployCategory, setDeployCategory] = useState("quick");
  const [strategiesDefaultTab, setStrategiesDefaultTab] = useState<"strategies" | "rollouts">("strategies");

  useEffect(() => {
    const fromHash = () => {
      const id = window.location.hash.slice(1);
      if (id === "server-deployment") {
        window.location.hash = "deployment-orchestrator";
        setDeployCategory("ssh");
        setSelected("deployment-orchestrator");
        return;
      }
      if (id === "rollouts") {
        window.location.hash = "deployment-strategies";
        setStrategiesDefaultTab("rollouts");
        setSelected("deployment-strategies");
        return;
      }
      if (id === "mesh-observability" || id === "health-checks") {
        window.location.hash = "centralized-observability";
        setSelected("centralized-observability");
        return;
      }
      if (NAV.some((f) => f.id === id)) setSelected(id);
    };
    fromHash();
    window.addEventListener("hashchange", fromHash);
    return () => window.removeEventListener("hashchange", fromHash);
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setCmdkOpen((open) => !open);
        return;
      }
      if (e.key !== "/" || e.metaKey || e.ctrlKey || e.altKey) return;
      const target = e.target;
      if (target instanceof HTMLElement && (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.tagName === "SELECT" || target.isContentEditable)) return;
      e.preventDefault();
      if (rail) {
        setCmdkOpen(true);
      } else {
        searchBoxRef.current?.querySelector<HTMLInputElement>("input")?.focus();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [rail]);

  const apps = useMemo(() => {
    const done = () => setTick((t) => t + 1);
    const rbacState = new RoleBasedAccessControlState();
    const catalogState = new ServiceCatalogState();
    const deployState = new DeploymentOrchestratorState();
    return {
      rbacState, catalogState, deployState,
      rbac: observe(new RoleBasedAccessControlController(rbacState, new RoleBasedAccessControlHttpAdapter(backendUrl)), done),
      catalog: observe(new ServiceCatalogController(catalogState, new ServiceCatalogHttpAdapter(backendUrl)), done),
      deploy: observe(new DeploymentOrchestratorController(deployState, new DeploymentOrchestratorHttpAdapter(backendUrl)), done)
    };
  }, [backendUrl, epoch]);
  const network = useMemo(() => createNetworkApps(backendUrl), [backendUrl, epoch]);
  const appsRef = useRef(apps);
  appsRef.current = apps;

  const token = apps.rbacState.token || "";
  const repositoryNames = useCallback(async (issued: string) => {
    const res = await new SourceControlHttpAdapter(backendUrl).repositories(issued);
    return res.success ? Object.fromEntries(res.data.map((r) => [r.publicId, `${r.owner}/${r.name}`])) : {};
  }, [backendUrl]);
  const go = (id: string) => { onRouterTransition(selected, id); window.location.hash = id; setSelected(id); menu.close(); };
  const viewInKubernetes = (f: ClusterFocus) => { setK8sFocus(f); go(CLUSTER); };
  const runOptions = readyRunOptions(apps.deployState.runs);
  const needsRuns = selected === "deployment-orchestrator" || selected === "deployment-strategies" || selected === "automated-rollback";
  useEffect(() => {
    if (token && needsRuns) void apps.deploy.fetchRuns(authHeaders(token)["X-Tenant-ID"] ?? "", token);
  }, [apps, token, needsRuns]);
  const loadRollbackTarget = useCallback(async (runId: string) => {
    const res = await new AutomatedRollbackHttpAdapter(backendUrl).getTarget(token, runId);
    return res.success ? res.data : null;
  }, [backendUrl, token]);
  const signInRef = useRef<Promise<void> | null>(null);
  const closeMenuRef = useRef(menu.close);
  closeMenuRef.current = menu.close;
  // WHY: still true after another tab removed the session, so dev-login never replaces a provider user.
  const providerRef = useRef(false);
  const renewAbortRef = useRef<AbortController | null>(null);
  const endSession = useCallback(() => {
    window.localStorage.removeItem(SESSION_KEY);
    providerRef.current = false;
    signInRef.current = null;
    renewAbortRef.current?.abort();
    setRenewal(null);
    setK8sFocus(null);
    setEpoch((e) => e + 1);
  }, []);
  const adopt = useCallback((session: Session) => {
    apps.rbacState.token = session.token;
    providerRef.current = Boolean(session.provider);
    setRenewal({ until: session.until });
    setTick((t) => t + 1);
  }, [apps]);
  const dropSession = useCallback(() => {
    endSession();
    window.location.hash = "role-based-access-control";
    setSelected("role-based-access-control");
    closeMenuRef.current();
  }, [endSession]);
  const renewProvider = useCallback(async (held: Session | null) => {
    const step = providerStep(held, Date.now());
    if (!held || step === "end") return dropSession();
    if (step !== "redirect") return adopt(held);
    window.localStorage.setItem(SESSION_KEY, JSON.stringify({ ...held, tried: true }));
    const abort = new AbortController();
    renewAbortRef.current = abort;
    // shortcut: two tabs reading the flag in the same instant both renew; take a Web Lock if the provider revokes reused tokens.
    const answer = await tracedFetch(RENEW_URL, { method: "POST", signal: AbortSignal.timeout(RENEW_EARLY_MS) }).catch(() => null);
    const renewed = await nextSession(answer, null);
    // WHY: signed out here or in another tab while waiting, so the answer belongs to the ended session.
    if (abort.signal.aborted) return;
    const stored = savedSession();
    if (!stored) return dropSession();
    if (renewed) {
      const session = { ...renewed, provider: true };
      window.localStorage.setItem(SESSION_KEY, JSON.stringify(session));
      return adopt(session);
    }
    // A failed renewal keeps a session that has not expired.
    if (stored.until <= Date.now()) return dropSession();
    adopt(stored);
  }, [adopt, dropSession]);
  const signOut = useCallback(async () => {
    const held = savedSession();
    endSession();
    const res = await tracedFetch("/auth/logout", { method: "POST", headers: held ? { authorization: `Bearer ${held.token}` } : {} }).catch(() => null);
    if (!held?.provider) return;
    const body = res?.ok ? await res.json().catch(() => null) as { url?: string; revoked?: boolean } | null : null;
    if (!body?.revoked) window.sessionStorage.setItem(NOTICE_KEY, "unrevoked");
    window.location.assign(body?.url ?? "/?auth=signout");
  }, [endSession]);
  const signIn = useCallback(async () => {
    if (signInRef.current) return signInRef.current;
    const task = (async () => {
      const held = savedSession();
      if (held?.provider || providerRef.current) return renewProvider(held);
      const res = await tracedFetch("/dev-login", { method: "POST" }).catch(() => null);
      if (res?.status === 409 || res?.status === 404) {
        // Drop the stored session first, or a failed provider sign-in would redirect again on load.
        endSession();
        return window.location.assign("/auth/start");
      }
      const session = await nextSession(res, savedSession());
      // WHY: signed out while waiting, the answer belongs to the ended session.
      if (appsRef.current !== apps) return;
      if (!session) return dropSession();
      window.localStorage.setItem(SESSION_KEY, JSON.stringify(session));
      adopt(session);
    })();
    signInRef.current = task;
    try {
      await task;
    } finally {
      if (signInRef.current === task) signInRef.current = null;
    }
  }, [apps, adopt, dropSession, endSession, renewProvider]);
  const handleSignIn = useCallback(() => { void signIn(); }, [signIn]);
  useEffect(() => {
    const session = savedSession();
    if (!session) return;
    providerRef.current = Boolean(session.provider);
    if (session.until > Date.now()) adopt(session);
    if (session.until - RENEW_EARLY_MS <= Date.now()) void signIn();
  }, [adopt, signIn]);
  useEffect(() => {
    if (!renewal) return;
    const timer = setTimeout(() => void signIn(), renewDelayMs(renewal.until, Date.now()));
    const checkOnReturn = () => {
      if (document.visibilityState === "visible" && renewal.until - RENEW_EARLY_MS <= Date.now()) {
        void signIn();
      }
    };
    document.addEventListener("visibilitychange", checkOnReturn);
    window.addEventListener("focus", checkOnReturn);
    return () => {
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", checkOnReturn);
      window.removeEventListener("focus", checkOnReturn);
    };
  }, [renewal, signIn]);
  const secretRefsPort = useMemo<SecretRefsPort>(() => {
    const secrets = new SecretsManagementHttpAdapter(backendUrl);
    return {
      async listActiveSecretPaths(issued: string): Promise<readonly string[]> {
        const paths: string[] = [];
        const seenCursors = new Set<string>();
        let cursor = "";
        for (let page = 0; page < 20; page++) {
          const res = await secrets.list(issued, cursor);
          if (!res.success) break;
          for (const item of res.data.items) {
            if (item.state === "active") paths.push(item.path);
          }
          const next = res.data.nextCursor;
          if (!next || seenCursors.has(next)) break;
          seenCursors.add(next);
          cursor = next;
        }
        return paths;
      }
    };
  }, [backendUrl]);
  const consoleProps = { token, baseUrl: backendUrl, onSignIn: handleSignIn };
  const consoles: Record<string, React.ReactNode> = {
    "role-based-access-control": <RoleBasedAccessControlViewComponent state={apps.rbacState} controller={apps.rbac} />,
    "service-catalog": <ServiceCatalogViewComponent state={apps.catalogState} controller={apps.catalog} token={token} />,
    "deployment-orchestrator": (
      <Tabs orientation="vertical" variant="pills" className="connector-tabs" value={deployCategory} onChange={(v) => v && setDeployCategory(v)} keepMounted={false}>
        <Tabs.List className="connector-rail" aria-label="Deployment categories">
          <Tabs.Tab value="quick" leftSection={<IconRocket size={18} aria-hidden="true" />}>
            <Stack gap={1} miw={0}>
              <Text size="sm" fw={600} lh={1.3} truncate>Quick deploy</Text>
              <Text size="xs" c="dimmed" lh={1.25} truncate>One-click cluster deploy</Text>
            </Stack>
          </Tabs.Tab>
          <Tabs.Tab value="manual" leftSection={<IconCpu size={18} aria-hidden="true" />}>
            <Stack gap={1} miw={0}>
              <Text size="sm" fw={600} lh={1.3} truncate>Manual deploy</Text>
              <Text size="xs" c="dimmed" lh={1.25} truncate>Build, image, process &amp; history</Text>
            </Stack>
          </Tabs.Tab>
          <Tabs.Tab value="live" leftSection={<IconStack2 size={18} aria-hidden="true" />}>
            <Stack gap={1} miw={0}>
              <Text size="sm" fw={600} lh={1.3} truncate>Live &amp; images</Text>
              <Text size="xs" c="dimmed" lh={1.25} truncate>Running workloads &amp; builds</Text>
            </Stack>
          </Tabs.Tab>
          <Tabs.Tab value="ssh" leftSection={<IconServer size={18} aria-hidden="true" />}>
            <Stack gap={1} miw={0}>
              <Text size="sm" fw={600} lh={1.3} truncate>SSH servers</Text>
              <Text size="xs" c="dimmed" lh={1.25} truncate>Private host deployments</Text>
            </Stack>
          </Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="quick">
          <QuickDeployView token={token} baseUrl={backendUrl} pollDecision={pollDecision} pollDelayMs={nextPollDelayMs} />
        </Tabs.Panel>
        <Tabs.Panel value="manual">
          <DeploymentOrchestratorViewComponent state={apps.deployState} controller={apps.deploy} token={token} sourcePicker={(value, onChange) => <SourcePicker token={token} value={value} onChange={onChange} />} strategyPicker={(value, onChange) => <StrategyPicker token={token} baseUrl={backendUrl} value={value} onChange={onChange} />} buildWorkflowAction={(source) => <BuildWorkflowProposalAction token={token} repositoryId={source.repositoryId} baseBranch={source.ref} />} onViewInKubernetes={viewInKubernetes} rollbackTarget={loadRollbackTarget} />
        </Tabs.Panel>
        <Tabs.Panel value="live">
          <DeployedNow state={apps.deployState} controller={apps.deploy} token={token} baseUrl={backendUrl} />
        </Tabs.Panel>
        <Tabs.Panel value="ssh">
          <ServerDeploymentsView token={token} baseUrl={backendUrl} onSignIn={handleSignIn} />
        </Tabs.Panel>
      </Tabs>
    ),
    "secrets-management": <SecretsManagementViewComponent {...consoleProps} />,
    "source-control-integration": <SourceControlIntegrationViewComponent {...consoleProps} secretRefsPort={secretRefsPort} onOpenConnectors={() => go(CONNECTORS)} />,
    "centralized-observability": (
      <LogExplorerView
        token={token}
        baseUrl={backendUrl}
        serverOps={<ServerObservabilityPanel token={token} baseUrl={backendUrl} onSignIn={handleSignIn} />}
        meshOps={<MeshViewComponent key="mesh-observability" state={network.meshState} controller={network.mesh} token={token} only="Observability" />}
        platformHealth={<LiveData sources={FEATURE_SOURCES["health-checks"] ?? NO_SOURCES} token={token} onSignIn={handleSignIn} />}
        onOpenConnectors={() => go(CONNECTORS)}
        overview={{
          errorBudget: () => <ErrorBudgetCard token={token} baseUrl={backendUrl} onOpen={() => go("slo-management")} />,
          incidents: <ActiveIncidentsCard token={token} baseUrl={backendUrl} onOpen={() => go("incident-management")} />,
          onCall: <OncallCard token={token} baseUrl={backendUrl} onOpen={() => go("incident-management")} />
        }}
      />
    ),
    [CLUSTER]: <ClusterOverviewView token={token} baseUrl={backendUrl} repositoryNames={repositoryNames} focus={k8sFocus} onSignIn={handleSignIn} />,
    ...buildDeliveryInfraConsoles({
      ...consoleProps,
      deployRuns: runOptions,
      strategiesDefaultTab,
      onOpenConnectors: () => go(CONNECTORS),
      onOpenClusters: () => go(CLUSTER),
      onOpenIncidents: () => go("incident-management")
    }),
    ...buildSecurityOpsConsoles({ ...consoleProps, onOpenAuditTrail: () => go("platform-audit-trail") })
  };
  const networkPages = buildNetworkConsoles({ token, baseUrl: backendUrl, apps: network, domains: { state: apps.catalogState, controller: apps.catalog } });
  const paletteItems = useMemo(
    () => NAV.map((f) => ({ ...f, icon: <CategoryIcon category={f.category} /> })),
    []
  );
  const def = FEATURES.find((f) => f.id === selected);
  const RollbackPage = OVERVIEWS[ROLLBACK];
  const matches = NAV.filter((f) => `${f.name} ${f.category} ${f.id}`.toLowerCase().includes(query.toLowerCase()));

  // Signed out, the portal shows only sign-in; the saved session is restored in the same pass that sets hydrated.
  if (!hydrated) return <Box data-portal-ready="false" />;
  if (!token) {
    return (
      <Box data-portal-ready="true">
        <Welcome onSignIn={handleSignIn} notice={<AuthNotice />} />
      </Box>
    );
  }

  return (
    <>
    <CommandPalette
      opened={cmdkOpen}
      items={paletteItems}
      selectedId={selected}
      onClose={() => setCmdkOpen(false)}
      onSelect={go}
    />
    <AppShell data-portal-ready="true" header={{ height: 52 }} navbar={{ width: rail ? 64 : 248, breakpoint: "md", collapsed: { mobile: !menuOpen } }} padding={16} transitionDuration={160}>
      <AppShell.Header style={{ borderBottom: "1px solid var(--border-subtle)" }}>
        <Group h="100%" px={16} justify="space-between" wrap="nowrap" gap={8}>
          <Group gap={8} wrap="nowrap" miw={0} style={{ flex: 1 }}>
            <Burger opened={menuOpen} onClick={menu.toggle} hiddenFrom="md" size="sm" aria-label="Toggle navigation" />
            <ThemeIcon size={28} radius="sm" variant="light" color="olive" style={{ flexShrink: 0 }}>
              <IconSitemap size={16} />
            </ThemeIcon>
            <Text size="md" fw={600} truncate style={{ fontFamily: "var(--font-display)", letterSpacing: "-0.02em" }}>Platform Portal</Text>
            <Badge visibleFrom="lg" size="xs" variant="light" color="olive" ff="monospace" className="tabular-nums" style={{ flexShrink: 0 }}>Version 1</Badge>
            <Box visibleFrom="sm" ml={8}>
              <button
                type="button"
                className="portal-cmdk-trigger"
                onClick={() => setCmdkOpen(true)}
                aria-label="Open command palette"
              >
                <Group gap={6} wrap="nowrap">
                  <IconSearch size={14} aria-hidden="true" />
                  <span>Search…</span>
                </Group>
                <Kbd size="xs">⌘K</Kbd>
              </button>
            </Box>
          </Group>
          <Group gap={8} wrap="nowrap" style={{ flexShrink: 0 }}>
            <Group gap={8} visibleFrom="md">
              <ConnectGitHub token={token} baseUrl={backendUrl} />
              <ConnectInfra token={token} baseUrl={backendUrl} onOpenInfra={() => go(CONNECTORS)} />
              <DevTools />
              {LINKS.map(([name, href]) => <Anchor key={name} size="sm" href={href} target="_blank" rel="noreferrer">{name}</Anchor>)}
            </Group>
            <AppButton compact intent="secondary" onClick={() => void signOut()}>Sign out</AppButton>
            <AppActionIcon compact variant="default" aria-label="Toggle dark mode" onClick={() => setColorScheme(scheme === "dark" ? "light" : "dark")}>
              {scheme === "dark" ? <IconSun size={16} /> : <IconMoon size={16} />}
            </AppActionIcon>
          </Group>
        </Group>
      </AppShell.Header>
      <AppShell.Navbar p={rail ? 8 : 12} bg="var(--bg-surface)">
        <Flex direction="column" h="100%" gap={8}>
          {rail ? (
            <Stack gap={6} align="center">
              <Tooltip label="Expand sidebar" position="right" withArrow>
                <Box visibleFrom="md">
                  <AppActionIcon
                    compact
                    variant="subtle"
                    aria-label="Expand sidebar"
                    onClick={() => setNavCollapsed(false)}
                  >
                    <IconLayoutSidebarLeftExpand size={16} aria-hidden="true" />
                  </AppActionIcon>
                </Box>
              </Tooltip>
              <Tooltip label="Search features (⌘K)" position="right" withArrow>
                <AppActionIcon
                  compact
                  variant="default"
                  aria-label="Search features"
                  onClick={() => setCmdkOpen(true)}
                >
                  <IconSearch size={15} aria-hidden="true" />
                </AppActionIcon>
              </Tooltip>
            </Stack>
          ) : (
            <Group gap={6} wrap="nowrap" align="center">
              <Box ref={searchBoxRef} style={{ flex: 1, minWidth: 0 }}>
                <AppTextInput
                  isSearch
                  clearable
                  compact
                  aria-label="Search features"
                  placeholder="Search"
                  value={query}
                  onChange={(e) => setQuery(e.currentTarget.value)}
                  rightSection={!query ? <Kbd size="xs">/</Kbd> : undefined}
                />
              </Box>
              <Tooltip label="Collapse sidebar" position="right" withArrow>
                <Box visibleFrom="md" style={{ flexShrink: 0 }}>
                  <AppActionIcon
                    compact
                    variant="subtle"
                    aria-label="Collapse sidebar"
                    onClick={() => setNavCollapsed(true)}
                  >
                    <IconLayoutSidebarLeftCollapse size={16} aria-hidden="true" />
                  </AppActionIcon>
                </Box>
              </Tooltip>
            </Group>
          )}
          <ScrollArea flex={1} type="hover" scrollbarSize={6}>
            {CATEGORIES.map((category) => {
              const items = (rail ? NAV : matches).filter((f) => f.category === category);
              if (!items.length) return null;
              return (
                <React.Fragment key={category}>
                  {rail ? (
                    <Divider my={6} color="var(--border-subtle)" />
                  ) : (
                    <Text fz={11} fw={600} tt="uppercase" lts="0.06em" c="dimmed" mt={14} mb={4} px={8}>{category}</Text>
                  )}
                  {items.map((f) => {
                    const isActive = f.id === selected;
                    const navLink = (
                      <NavLink
                        key={f.id}
                        component="button"
                        label={rail ? null : <Text size="sm" fw={isActive ? 600 : 500} c={isActive ? "var(--text-primary)" : "var(--text-secondary)"} truncate>{f.name}</Text>}
                        aria-label={rail ? f.name : undefined}
                        active={isActive}
                        color={isActive ? "olive" : undefined}
                        variant="light"
                        py={rail ? 8 : 6}
                        px={rail ? 0 : 8}
                        leftSection={<CategoryIcon category={f.category} active={isActive} />}
                        styles={rail ? { root: { justifyContent: "center" }, body: { display: "none" }, section: { margin: 0 } } : undefined}
                        style={{ borderRadius: "var(--mantine-radius-sm)" }}
                        onClick={() => go(f.id)}
                        rightSection={!rail && f.planned ? <Badge size="xs" variant="outline" color="gray" style={{ flexShrink: 0 }}>Soon</Badge> : null}
                      />
                    );
                    return rail ? (
                      <Tooltip key={f.id} label={f.name} position="right" withArrow>
                        {navLink}
                      </Tooltip>
                    ) : navLink;
                  })}
                </React.Fragment>
              );
            })}
          </ScrollArea>
          <Box hiddenFrom="md">
            <Divider mb={8} />
            <Stack gap={8}>
              <Text fz={12} fw={500} tt="uppercase" lts="0.06em" c="dimmed">Platform Tools</Text>
              <Group gap={8} wrap="wrap">
                <ConnectGitHub token={token} baseUrl={backendUrl} />
                <ConnectInfra token={token} baseUrl={backendUrl} onOpenInfra={() => go(CONNECTORS)} />
                <DevTools />
                {LINKS.map(([name, href]) => <Anchor key={name} size="sm" href={href} target="_blank" rel="noreferrer">{name}</Anchor>)}
              </Group>
            </Stack>
          </Box>
        </Flex>
      </AppShell.Navbar>
      <AppShell.Main>
        <AuthNotice />
        <RefDataProvider token={token} baseUrl={backendUrl}>
          <ClusterFormProvider form={(props) => <RegisterClusterDialog ssp={new SelfServiceProvisioningHttpAdapter(backendUrl)} token={token} opened {...props} />}>
            <Box key={epoch} w="100%">
              <FeatureBoundary key={selected} onError={(error) => recordClientError(error, { boundary: "app.feature" })}>
              {selected in networkPages ? networkPages[selected] : selected === MASTER ? <MasterDataPage /> : selected === CONNECTORS ? (
                <OverviewTabs id={CONNECTORS} label="Connections" token={token} open={go}><ConnectorsViewComponent
                  {...consoleProps}
                  servers={<ServerConnections token={token} baseUrl={backendUrl} />}
                  monitoring={<ConnectionsView token={token} baseUrl={backendUrl} />}
                  extraCategories={[
                    {
                      value: "git",
                      label: "Git providers",
                      phrase: "Git providers",
                      description: "Connect GitHub, GitLab, and source control accounts.",
                      content: <SourceControlConnectionsPanel {...consoleProps} secretRefsPort={secretRefsPort} />
                    },
                    {
                      value: "docker",
                      label: "Docker hosts",
                      phrase: "Docker hosts",
                      description: "Register and connect remote Docker engine hosts.",
                      content: <DockerHostConnectionsPanel {...consoleProps} />
                    }
                  ]}
                /></OverviewTabs>
              ) : def
                ? <StaticFeature def={def} console={consoles[def.id]} token={token} onSignIn={handleSignIn} open={go} deepLink={(selected === CLUSTER && Boolean(k8sFocus)) || (selected === "deployment-orchestrator" && deployCategory !== "quick") || (selected === "deployment-strategies" && strategiesDefaultTab === "rollouts")} />
                : <AutomatedRollbackViewComponent token={token} baseUrl={backendUrl} onSignIn={handleSignIn} deployRuns={runOptions} overview={RollbackPage && ((showConsole) => <RollbackPage token={token} baseUrl={backendUrl} open={(id) => (id === ROLLBACK ? showConsole() : go(id))} />)} />}
              </FeatureBoundary>
            </Box>
          </ClusterFormProvider>
        </RefDataProvider>
      </AppShell.Main>
    </AppShell>
    </>
  );
}
