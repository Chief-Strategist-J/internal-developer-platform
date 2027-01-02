import assert from "node:assert/strict";
import test from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { FEATURES } from "../../../app/flows";
import { formatConnectError } from "../../../app/connect-github";
import { theme } from "../../../shared/theme/theme";
import { KUBERNETES_TABS, TABS, type TabId } from "../constants/cluster-overview.constants";
import { ClusterManagementHttpAdapter } from "../adapter/cluster-management.adapter";
import { ClusterOverviewHttpAdapter } from "../adapter/cluster-overview.adapter";
import type { ClusterWire } from "../models/cluster-management.model";
import type { OverviewWire } from "../models/cluster-overview.model";
import { formatStructuredKey, StructuredDataView } from "../ui/cluster-management.forms";
import { ClusterRecordCard } from "../ui/cluster-management.tab";
import { ClusterOverviewShell } from "../ui/cluster-overview.shell";
import { CapacitySummary, ClusterSummary, EndpointBadges, NetworkTab, ResourceQuantities, VolumesTab } from "../ui/cluster-overview.tabs";
import { ImageSummaryTable, partitionClusterApps, splitImageReference } from "../ui/cluster-overview.view";

function render(node: React.ReactElement): string {
  return renderToStaticMarkup(React.createElement(MantineProvider, { theme }, node));
}

test("ClusterSummary renders identity strip, KPI cards, and individual pod phase badges", () => {
  const overview: OverviewWire = {
    identity: { name: "prod-us-east", serverVersion: "v1.31.2", platform: "linux/amd64", provider: "gke", reachable: true },
    health: { nodesReady: 3, nodesNotReady: 0, podsByPhase: { Running: 12, Pending: 2 }, warningEvents: 0, namespacesShown: 4 }
  };
  const html = render(React.createElement(ClusterSummary, { overview }));
  assert.ok(html.includes("prod-us-east"));
  assert.ok(html.includes("Reachable"));
  assert.ok(html.includes("Health: healthy"));
  assert.ok(html.includes("Server version"));
  assert.ok(html.includes("v1.31.2"));
  assert.ok(html.includes("Platform"));
  assert.ok(html.includes("linux/amd64"));
  assert.ok(html.includes("Provider"));
  assert.ok(html.includes("gke"));
  assert.ok(html.includes("Nodes ready"));
  assert.ok(html.includes("Nodes not ready"));
  assert.ok(html.includes("Warning events"));
  assert.ok(html.includes("Namespaces shown"));
  assert.ok(html.includes("Pods by phase"));
  assert.ok(html.includes("Running: 12"));
  assert.ok(html.includes("Pending: 2"));
  assert.ok(!html.includes("No tenant pods"));
  assert.ok(!html.includes("No tenant namespaces shown"));
});

test("ClusterSummary handles empty metadata, unreachable cluster, and zero namespaces guidance", () => {
  const unreachableOverview: OverviewWire = {
    identity: { name: "", serverVersion: "", platform: "", provider: "", reachable: false },
    health: { nodesReady: 0, nodesNotReady: 2, podsByPhase: {}, warningEvents: 3, namespacesShown: 0 }
  };
  const unreachableHtml = render(React.createElement(ClusterSummary, { overview: unreachableOverview }));
  assert.ok(unreachableHtml.includes("Cluster"));
  assert.ok(unreachableHtml.includes("Unreachable"));
  assert.ok(unreachableHtml.includes("Health: unreachable"));
  assert.ok(unreachableHtml.includes("Restricted"));
  assert.ok(unreachableHtml.includes("No tenant pods"));
  assert.ok(unreachableHtml.includes("No tenant namespaces shown"));
  assert.ok(unreachableHtml.includes("Create namespace"));

  const emptyReachableOverview: OverviewWire = {
    identity: { name: "local-kind", serverVersion: "v1.30.0", platform: "", provider: "", reachable: true },
    health: { nodesReady: 1, nodesNotReady: 0, podsByPhase: {}, warningEvents: 1, namespacesShown: 0 }
  };
  const reachableHtml = render(React.createElement(ClusterSummary, { overview: emptyReachableOverview }));
  assert.ok(reachableHtml.includes("Health: degraded"));
  assert.ok(reachableHtml.includes("—"));
  assert.ok(reachableHtml.includes("Create namespace"));
});

test("formatStructuredKey formats camelCase and snake_case keys while preserving Kubernetes label keys", () => {
  assert.equal(formatStructuredKey("serverVersion"), "Server version");
  assert.equal(formatStructuredKey("clusterId"), "Cluster ID");
  assert.equal(formatStructuredKey("podIp"), "Pod IP");
  assert.equal(formatStructuredKey("nodes_ready"), "Nodes ready");
  assert.equal(formatStructuredKey("app.kubernetes.io/part-of"), "app.kubernetes.io/part-of");
});

test("StructuredDataView renders tables, badges, nested sections, and strips secret values without raw JSON", () => {
  const payload = {
    clusterId: "prod-1",
    serverVersion: "v1.31.2",
    reachable: true,
    dryRun: false,
    status: "healthy",
    evictedPods: ["api-0", "worker-1"],
    data: { token: "super-secret-value" },
    nested: { stringData: { password: "leaked" }, phase: "Running" },
    components: [{ name: "apiserver", healthy: true, message: "ok" }]
  };
  const html = render(React.createElement(StructuredDataView, { data: payload }));
  assert.ok(html.includes("<table"));
  assert.ok(html.includes("Cluster ID"));
  assert.ok(html.includes("Server version"));
  assert.ok(html.includes("Reachable"));
  assert.ok(html.includes("Yes"));
  assert.ok(html.includes("No"));
  assert.ok(html.includes("healthy"));
  assert.ok(html.includes("api-0"));
  assert.ok(html.includes("worker-1"));
  assert.ok(html.includes("Nested"));
  assert.ok(html.includes("Running"));
  assert.ok(html.includes("Components"));
  assert.ok(html.includes("apiserver"));
  assert.ok(!html.includes("super-secret-value"));
  assert.ok(!html.includes("leaked"));
  assert.ok(!html.includes("<pre"));
});

test("FEATURES cluster-overview frames both Kubernetes clusters and Docker hosts", () => {
  const entry = FEATURES.find((f) => f.id === "cluster-overview");
  assert.ok(entry);
  assert.equal(entry.id, "cluster-overview");
  assert.match(entry.name, /Docker/i);
  assert.match(entry.summary, /Kubernetes/i);
  assert.match(entry.summary, /Docker/i);
});

test("TABS and TabId stay backwards-compatible alongside KUBERNETES_TABS", () => {
  const tabIds: TabId[] = TABS.map((t) => t.id);
  assert.ok(tabIds.includes("apps"));
  assert.ok(tabIds.includes("docker"));
  assert.equal(KUBERNETES_TABS.length, 8);
  assert.deepEqual(
    KUBERNETES_TABS.map((t) => t.id),
    ["apps", "cluster", "workloads", "network", "volumes", "footprint", "capacity", "manage"]
  );
});

test("ClusterOverviewShell renders Kubernetes runtime hierarchy, 8 K8s tabs, namespace selector, and Create / Register Cluster button", () => {
  const html = render(
    React.createElement(ClusterOverviewShell, {
      token: "test-token",
      baseUrl: "",
      applications: React.createElement("div", null, "Apps panel")
    })
  );
  assert.ok(html.includes("Infrastructure &gt; Kubernetes Cluster"));
  assert.ok(html.includes("Kubernetes Cluster"));
  assert.ok(html.includes("Docker Hosts"));
  assert.ok(html.includes("Create / Register Cluster"));
  assert.ok(html.includes("Namespace"));
  assert.ok(html.includes("All namespaces"));
  assert.ok(html.includes("Applications"));
  assert.ok(html.includes("Cluster"));
  assert.ok(html.includes("Workloads &amp; events"));
  assert.ok(html.includes("Network"));
  assert.ok(html.includes("Volumes"));
  assert.ok(html.includes("Where is my app"));
  assert.ok(html.includes("Manage clusters"));
  assert.ok(!html.includes("Docker Engine Runtime"));
});

test("ClusterOverviewShell hides Kubernetes namespace selector and shows Docker Engine Runtime banner in Docker Hosts mode", () => {
  for (const props of [
    { initialRuntime: "docker" as const },
    { initialTab: "docker" as const }
  ]) {
    const html = render(
      React.createElement(ClusterOverviewShell, {
        token: "test-token",
        baseUrl: "",
        applications: React.createElement("div", null, "Apps panel"),
        ...props
      })
    );
    assert.ok(html.includes("Infrastructure &gt; Docker Engine Runtime"));
    assert.ok(html.includes("Docker Engine Runtime"));
    assert.ok(html.includes("Create / Register Cluster"));
    assert.ok(html.includes("Docker host"));
    assert.ok(html.includes("Containers"));
    assert.ok(!html.includes("All namespaces"));
    assert.ok(!html.includes("Where is my app"));
    assert.ok(!html.includes("Manage clusters"));
  }
});

test("ClusterRecordCard renders structured fields, status/reachable badges, and em-dash fallbacks when empty", () => {
  const populated: ClusterWire = {
    id: "prod-1",
    name: "prod-cluster",
    displayName: "Production East",
    description: "Primary tenant cluster",
    environment: "production",
    location: "us-central1",
    provider: "gke",
    serverVersion: "v1.31.2",
    platform: "linux/amd64",
    reachable: true,
    status: "healthy",
    labels: { env: "prod" },
    annotations: { team: "platform" },
    version: 4,
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-01-02T00:00:00Z"
  };
  const populatedHtml = render(React.createElement(ClusterRecordCard, { cluster: populated }));
  assert.ok(populatedHtml.includes("Display name"));
  assert.ok(populatedHtml.includes("Production East"));
  assert.ok(populatedHtml.includes("Reachable"));
  assert.ok(populatedHtml.includes("Status: healthy"));
  assert.ok(populatedHtml.includes("Server version"));
  assert.ok(populatedHtml.includes("v1.31.2"));
  assert.ok(populatedHtml.includes("Platform"));
  assert.ok(populatedHtml.includes("linux/amd64"));
  assert.ok(populatedHtml.includes("Provider"));
  assert.ok(populatedHtml.includes("gke"));
  assert.ok(populatedHtml.includes("Environment"));
  assert.ok(populatedHtml.includes("production"));
  assert.ok(populatedHtml.includes("Location"));
  assert.ok(populatedHtml.includes("us-central1"));
  assert.ok(populatedHtml.includes("Version"));
  assert.ok(populatedHtml.includes("4"));
  assert.ok(populatedHtml.includes("Created"));
  assert.ok(populatedHtml.includes("2026-01-01T00:00:00Z"));
  assert.ok(populatedHtml.includes("Labels"));
  assert.ok(populatedHtml.includes("env=prod"));
  assert.ok(populatedHtml.includes("Annotations"));
  assert.ok(populatedHtml.includes("team=platform"));

  const emptyCluster: ClusterWire = {
    id: "c-empty",
    name: "",
    displayName: "",
    description: "",
    environment: "",
    location: "",
    provider: "",
    serverVersion: "",
    platform: "",
    reachable: false,
    status: "",
    labels: {},
    annotations: {},
    version: 0,
    createdAt: "",
    updatedAt: ""
  };
  const emptyHtml = render(React.createElement(ClusterRecordCard, { cluster: emptyCluster }));
  assert.ok(emptyHtml.includes("Not reachable"));
  assert.ok(emptyHtml.includes("Status: —"));
  assert.ok(emptyHtml.includes("—"));
});

test("CapacitySummary renders 5 KPI cards, unbound/bound badges, and zero-claim onboarding alert", () => {
  const zeroHtml = render(
    React.createElement(CapacitySummary, {
      totals: { claims: 0, unbound: 0, requested: 0, allocated: 0, provided: 0 },
      namespace: "payments",
      onCreateClaim: () => undefined
    })
  );
  assert.ok(zeroHtml.includes("Capacity summary"));
  assert.ok(zeroHtml.includes("Total claims"));
  assert.ok(zeroHtml.includes("Unbound claims"));
  assert.ok(zeroHtml.includes("Requested"));
  assert.ok(zeroHtml.includes("Allocated"));
  assert.ok(zeroHtml.includes("Provided by volumes"));
  assert.ok(zeroHtml.includes("0 B"));
  assert.ok(zeroHtml.includes("No persistent volume claims"));
  assert.ok(zeroHtml.includes("Create volume claim"));
  assert.ok(!zeroHtml.includes("All bound"));

  const allBoundHtml = render(
    React.createElement(CapacitySummary, {
      totals: { claims: 3, unbound: 0, requested: 4 * 1024 ** 3, allocated: 4 * 1024 ** 3, provided: 8 * 1024 ** 3 }
    })
  );
  assert.ok(allBoundHtml.includes("All bound"));
  assert.match(allBoundHtml, /--badge-color:var\(--mantine-color-green-/);
  assert.ok(allBoundHtml.includes("4 GiB"));
  assert.ok(allBoundHtml.includes("8 GiB"));
  assert.ok(!allBoundHtml.includes("No persistent volume claims"));

  const unboundHtml = render(
    React.createElement(CapacitySummary, {
      totals: { claims: 4, unbound: 2, requested: 2 * 1024 ** 3, allocated: 1024 ** 3, provided: 2 * 1024 ** 3 }
    })
  );
  assert.ok(unboundHtml.includes("2 unbound"));
  assert.match(unboundHtml, /--badge-color:var\(--mantine-color-orange-/);
  assert.ok(!unboundHtml.includes("All bound"));
});

test("NetworkTab renders Create service action in Services section alongside network sections", () => {
  const api = new ClusterOverviewHttpAdapter("https://idp.example", "tok");
  const managementApi = new ClusterManagementHttpAdapter("https://idp.example", "tok", "default");
  const html = render(
    React.createElement(NetworkTab, {
      api,
      managementApi,
      namespace: "payments",
      namespaces: [{ name: "payments", status: "Active", labels: {}, quotas: [], limitRanges: [], createdAt: "2026-01-01T00:00:00Z" }],
      version: 1
    })
  );
  assert.ok(html.includes("Services"));
  assert.ok(html.includes("Create service"));
  assert.ok(html.includes("Ingresses and routes"));
  assert.ok(html.includes("Network policies"));
});

test("VolumesTab renders Create volume claim action and storage sections", () => {
  const api = new ClusterOverviewHttpAdapter("https://idp.example", "tok");
  const html = render(
    React.createElement(VolumesTab, {
      api,
      namespace: "payments",
      namespaces: [{ name: "payments", status: "Active", labels: {}, quotas: [], limitRanges: [], createdAt: "2026-01-01T00:00:00Z" }],
      version: 1
    })
  );
  assert.ok(html.includes("Persistent volume claims"));
  assert.ok(html.includes("Create volume claim"));
  assert.ok(html.includes("Persistent volumes"));
  assert.ok(html.includes("Storage classes"));
});

test("ResourceQuantities and EndpointBadges render clean badges and em-dash without semicolons", () => {
  const plainText = (html: string) => {
    let current = html;
    let previous: string;
    do {
      previous = current;
      current = current.replace(/<style[^>]*>[\s\S]*?<\/style>/g, "");
    } while (current !== previous);
    return current.replace(/<[^>]+>/g, " ");
  };
  const emptyHtml = render(React.createElement(ResourceQuantities, {}));
  assert.ok(emptyHtml.includes("—"));
  assert.ok(!plainText(emptyHtml).includes(";"));
  assert.ok(!emptyHtml.includes("Requests None"));

  const populatedHtml = render(
    React.createElement(ResourceQuantities, {
      requests: { cpu: "250m", memory: "256Mi" },
      limits: { cpu: "500m" }
    })
  );
  assert.ok(populatedHtml.includes("Requests:"));
  assert.ok(populatedHtml.includes("cpu=250m"));
  assert.ok(populatedHtml.includes("memory=256Mi"));
  assert.ok(populatedHtml.includes("Limits:"));
  assert.ok(populatedHtml.includes("cpu=500m"));
  assert.ok(!plainText(populatedHtml).includes(";"));

  const endpointsHtml = render(React.createElement(EndpointBadges, { ready: 2, notReady: 1 }));
  assert.ok(endpointsHtml.includes("2 ready"));
  assert.ok(endpointsHtml.includes("1 not ready"));
});

test("splitImageReference separates repository from tag or digest while preserving registry ports", () => {
  assert.deepEqual(splitImageReference("ghcr.io/acme/api:v1.2.3"), { repository: "ghcr.io/acme/api", version: "v1.2.3" });
  assert.deepEqual(splitImageReference("localhost:5000/api:v1"), { repository: "localhost:5000/api", version: "v1" });
  assert.deepEqual(splitImageReference("localhost:5000/api"), { repository: "localhost:5000/api", version: "" });
  assert.deepEqual(splitImageReference("ghcr.io/acme/api@sha256:abc123"), { repository: "ghcr.io/acme/api", version: "sha256:abc123" });
  assert.deepEqual(splitImageReference(""), { repository: "—", version: "" });
});

test("partitionClusterApps separates platform-deployed apps from system and external workloads", () => {
  const apps = [
    { namespace: "payments", name: "billing-api", image: "ghcr.io/acme/billing:1.0.0", desired: 2, ready: 2, managed: true, repositoryId: "r1", ref: "main", commitSha: "1234567890" },
    { namespace: "kube-system", name: "coredns", image: "registry.k8s.io/coredns/coredns:v1.11.1", desired: 2, ready: 2, managed: false, repositoryId: "", ref: "", commitSha: "" },
    { namespace: "argocd", name: "argocd-server", image: "quay.io/argoproj/argocd:v2.11.0", desired: 1, ready: 1, managed: true, repositoryId: "", ref: "", commitSha: "" },
    { namespace: "payments", name: "redis-cache", image: "redis:7.2", desired: 1, ready: 1, managed: false, repositoryId: "", ref: "", commitSha: "" }
  ];
  const { deployed, system } = partitionClusterApps(apps);
  assert.deepEqual(deployed.map((a) => a.name), ["billing-api"]);
  assert.deepEqual(system.map((a) => a.name), ["coredns", "argocd-server", "redis-cache"]);
});

test("ImageSummaryTable renders repository, version badge, Deployed by platform badge, and code details", () => {
  const apps = [
    { namespace: "payments", name: "billing-api", image: "ghcr.io/acme/billing:1.0.0", desired: 2, ready: 2, managed: true, repositoryId: "repo-1", ref: "main", commitSha: "abcdef123456" },
    { namespace: "kube-system", name: "coredns", image: "registry.k8s.io/coredns/coredns:v1.11.1", desired: 2, ready: 2, managed: false, repositoryId: "", ref: "", commitSha: "" }
  ];
  const html = render(React.createElement(ImageSummaryTable, { apps, repos: { "repo-1": "acme/billing" } }));
  assert.ok(html.includes("billing-api"));
  assert.ok(html.includes("ghcr.io/acme/billing"));
  assert.ok(html.includes("1.0.0"));
  assert.ok(html.includes("Deployed by platform"));
  assert.ok(html.includes("acme/billing @ main @ abcdef12"));
  assert.ok(html.includes("coredns"));
  assert.ok(html.includes("v1.11.1"));
  assert.ok(html.includes("Outside the platform"));
  assert.ok(html.includes("Not recorded"));
});

test("formatConnectError maps SCI-SECRET-UNRESOLVED and credential reference errors to actionable KMS guidance", () => {
  const byMessage = formatConnectError(new Error("credential reference does not resolve for this tenant"));
  assert.match(byMessage, /Saved GitHub token could not be resolved/);
  assert.match(byMessage, /Secrets KMS is unconfigured/);

  const coded = Object.assign(new Error("rejected"), { code: "SCI-SECRET-UNRESOLVED" });
  assert.match(formatConnectError(coded), /Saved GitHub token could not be resolved/);

  assert.equal(formatConnectError(new Error("network timeout")), "network timeout");
});
