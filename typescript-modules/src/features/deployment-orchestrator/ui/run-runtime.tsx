"use client";

/**
 * What the cluster reports for one run: addresses, restart and network setup.
 */
import { useCallback, useEffect, useState } from "react";
import { Anchor, Group, Modal, Stack, Text } from "@mantine/core";
import { ROUTING_ENDPOINTS } from "../../../shared/constants/routing.constants";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { safeHttpUrl } from "../../../shared/utils.url";
import { KINDS, RoutingFormDialog, routingUrl } from "../../routing/index";
import type { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { CLUSTER_RUNTIME_PATHS, type AppFootprintView, type ClusterOption } from "../models/deployment-orchestrator.app-deployment.model";
import type { DeploymentRunModel } from "../models/deployment-orchestrator.model";
import { OrchestratorSectionCard } from "./orchestrator-panel";
import { RunInsights } from "./run-insights";

/** The routing contract requires destination weights to sum to this; a run has one destination. */
const FULL_WEIGHT = 100;
const VIRTUAL_SERVICE = KINDS.find((kind) => kind.collection === ROUTING_ENDPOINTS.virtualServices)!;

type Props = Readonly<{ run: DeploymentRunModel; controller: DeploymentOrchestratorController; token: string }>;
type Workload = NonNullable<AppFootprintView["workloads"]>[number];

export function RunRuntime({ run, controller, token }: Props) {
  const [footprint, setFootprint] = useState<AppFootprintView | null>(null);
  const [clusters, setClusters] = useState<ClusterOption[]>([]);
  const [clusterId, setClusterId] = useState("");
  const [detail, setDetail] = useState<DeploymentRunModel | null>(null);
  const [problem, setProblem] = useState("");
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [restarting, setRestarting] = useState<Workload | null>(null);
  const [networking, setNetworking] = useState(false);

  const load = useCallback(async () => {
    if (!token) return;
    const [found, listed, read] = await Promise.all([controller.getFootprint(run.namespace, run.service_name, token), controller.listClusters(token), controller.getRun(run.id, run.tenant_id, token)]);
    setDetail(read.success ? read.data : null);
    setFootprint(found.success ? found.data : null);
    setProblem([found, listed, read].map((res) => (res.success ? "" : res.error.message)).filter(Boolean).join(" "));
    if (!listed.success) return;
    setClusters(listed.data);
    if (listed.data.length === 1) setClusterId(listed.data[0]!.id);
  }, [controller, run.id, run.tenant_id, run.namespace, run.service_name, token]);
  useEffect(() => { void load(); }, [load, run.status]);

  const restart = async (workload: Workload) => {
    setRestarting(null);
    const res = await controller.createAppResource(CLUSTER_RUNTIME_PATHS.restart(clusterId, workload.kind, workload.namespace, workload.name), undefined, token);
    setNotice({ ok: res.success, text: res.success ? `Restart of ${workload.name} requested.` : res.error.message });
    if (res.success) await load();
  };

  const services = footprint?.services ?? [];
  const urls = (footprint?.ingresses ?? []).flatMap((ingress) => ingress.urls ?? []);
  const external = services.flatMap((service) => [...(service.loadBalancerIngress ?? []), ...(service.externalIps ?? [])]
    .flatMap((host) => (service.ports ?? []).map((p) => `${host}:${p.port}`)));
  const nodePorts = services.flatMap((service) => (service.ports ?? []).filter((p) => p.nodePort).map((p) => p.nodePort));

  return (
    <OrchestratorSectionCard title="Running application" actions={<AppButton compact intent="secondary" onClick={() => void load()}>Refresh</AppButton>}>
      <Stack gap="xs">
        {problem && <NoticeAlert notice={{ ok: false, text: problem }} onClose={() => setProblem("")} />}
        {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
        {services.map((service) => <Text key={service.name} size="sm">Inside the cluster: {service.dnsName}{(service.ports ?? []).map((p) => `:${p.port}`).join(" ")}</Text>)}
        {urls.map((url) => {
          const href = safeHttpUrl(url);
          return <Text key={url} size="sm">Network URL: {href ? <Anchor href={href} target="_blank" rel="noreferrer">{url}</Anchor> : url}</Text>;
        })}
        {external.map((address) => <Text key={address} size="sm">Network address: {address}</Text>)}
        {nodePorts.length > 0 && <Text size="sm">Node ports: {nodePorts.join(", ")} (the platform does not report which node address to use)</Text>}
        {footprint && urls.length === 0 && external.length === 0 && <Text size="sm">The cluster reports no network URL: this application has no ingress or load balancer.</Text>}
        <AppSelect label="Cluster" data={clusters.map((c) => ({ value: c.id, label: c.name }))} value={clusterId || null} onChange={(v) => setClusterId(v ?? "")} />
        {!clusterId && <Text size="sm" c="dimmed">{clusters.length === 0 ? "No cluster is connected. Add one under Cluster overview to restart or configure the network." : "Choose a cluster to restart or configure the network."}</Text>}
        {(footprint?.workloads ?? []).map((workload) => (
          <Group key={`${workload.kind}/${workload.name}`} justify="space-between" wrap="wrap" gap={UI_SPACE.sm}>
            <Text size="sm">{workload.kind} {workload.name}: {workload.ready} of {workload.desired} ready</Text>
            <AppButton compact intent="secondary" disabled={!clusterId} onClick={() => setRestarting(workload)}>Restart</AppButton>
          </Group>
        ))}
        <RunInsights run={run} detail={detail} clusterId={clusterId} token={token} />
        {run.status === "READY" && <Group wrap="wrap"><AppButton compact intent="secondary" disabled={!clusterId} onClick={() => setNetworking(true)}>Configure network</AppButton></Group>}
      </Stack>
      <Modal opened={Boolean(restarting)} onClose={() => setRestarting(null)} title="Restart application" centered trapFocus closeOnEscape>
        {restarting && (
          <Stack gap={UI_SPACE.lg}>
            <Text size="sm">Restart {restarting.name} in {restarting.namespace}? Its copies are replaced one rollout at a time.</Text>
            <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton intent="secondary" onClick={() => setRestarting(null)}>Cancel</AppButton>
              <AppButton intent="danger" onClick={() => void restart(restarting)}>Restart</AppButton>
            </Group>
          </Stack>
        )}
      </Modal>
      {networking && (
        <RoutingFormDialog
          onClose={() => setNetworking(false)}
          request={{
            title: "Configure network: enter the host name",
            fields: VIRTUAL_SERVICE.fields,
            initial: {
              environment: run.environment, namespace: run.namespace, name: run.service_name,
              routes: [{ destinations: [{ host: services[0]?.dnsName || run.service_name, port: run.port, weight: FULL_WEIGHT }] }]
            },
            submit: async (body) => {
              const res = await controller.createAppResource(routingUrl(VIRTUAL_SERVICE.collection, { clusterId }), body, token);
              if (!res.success) return res.error.message;
              setNotice({ ok: true, text: "Network change planned. Approve and apply it under Routing, Network changes." });
              return "";
            }
          }}
        />
      )}
    </OrchestratorSectionCard>
  );
}
