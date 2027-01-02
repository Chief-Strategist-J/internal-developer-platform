"use client";

import React, { useMemo, useState } from "react";
import { Alert, Badge, Code, Group, Paper, SimpleGrid, Stack, Table } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppSwitch } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import {
  AutoscalingHttpAdapter,
  EvaluatePlanInput,
  ReplicaWriter,
  ScalingEnvironment,
  ScalingEvaluationModel,
  SignalState,
  VPAMode
} from "../adapter/autoscaling.adapter";

// The workload's requests and the capacity ceilings are facts only the person knows, so none has a default.
const CAPACITY_FIELDS = [
  ["cpuMilli", "CPU request (millicores)"],
  ["memoryBytes", "Memory request (bytes)"],
  ["quotaCpuMilli", "CPU quota (millicores)"],
  ["quotaPods", "Pod quota"],
  ["nodePoolMaxPods", "Node pool pod limit"],
  ["ipHeadroomPods", "Pod IP headroom"],
  ["budgetMaxPods", "Budget pod limit"],
  ["projectedSpend", "Projected spend (minor units)"],
  ["tenantBudget", "Tenant budget (minor units)"]
] as const;
type Capacity = Record<(typeof CAPACITY_FIELDS)[number][0], string>;
const EMPTY_CAPACITY = Object.fromEntries(CAPACITY_FIELDS.map(([key]) => [key, ""])) as Capacity;

interface EvaluationHistoryEntry {
  id: string;
  workload: string;
  environment: ScalingEnvironment;
  minReplicas: number;
  maxReplicas: number;
  evaluation: ScalingEvaluationModel;
  evaluatedAt: string;
}

export function AutoscalingViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new AutoscalingHttpAdapter(baseUrl), [baseUrl]);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [latest, setLatest] = useState<ScalingEvaluationModel | null>(null);
  const [history, setHistory] = useState<readonly EvaluationHistoryEntry[]>([]);

  const [namespace, setNamespace] = useState("");
  const [workloadName, setWorkloadName] = useState("");
  const [environment, setEnvironment] = useState<ScalingEnvironment>("PRODUCTION");
  const [tier, setTier] = useState("TIER_1");
  const [writer, setWriter] = useState<ReplicaWriter>("HPA");
  const [minReplicas, setMinReplicas] = useState(3);
  const [maxReplicas, setMaxReplicas] = useState(12);
  const [zones, setZones] = useState(3);
  const [scaleToZero, setScaleToZero] = useState(false);
  const [synchronousApi, setSynchronousApi] = useState(true);
  const [topologySpreadDeclared, setTopologySpreadDeclared] = useState(true);
  const [signalState, setSignalState] = useState<SignalState>("AVAILABLE");
  const [vpaMode, setVpaMode] = useState<VPAMode>("OFF");
  const [capacity, setCapacity] = useState<Capacity>(EMPTY_CAPACITY);

  const buildInput = (): EvaluatePlanInput => ({
    plan: {
      workload: { namespace: namespace.trim(), name: workloadName.trim(), kind: "Deployment" },
      environment,
      tier: tier.trim(),
      replicaWriters: [writer],
      replicasPinnedInGit: false,
      minReplicas,
      maxReplicas,
      zones,
      topologySpreadDeclared,
      scaleToZero,
      synchronousApi,
      horizontalMetrics: ["cpu", "requests_per_second"],
      requests: { cpuMilli: capacity.cpuMilli, memoryBytes: capacity.memoryBytes },
      vertical: { mode: vpaMode, metrics: [] },
      rolloutSurgePods: 2,
      canaryPods: 1
    },
    policy: {
      tier: tier.trim(),
      minReplicasFloor: environment === "PRODUCTION" ? 2 : 1,
      minZones: environment === "PRODUCTION" ? 2 : 1,
      scaleToZero: false,
      topologySpread: true,
      tierCritical: tier === "TIER_0" || tier === "TIER_1"
    },
    ceilings: {
      quotaCpuMilli: capacity.quotaCpuMilli,
      quotaPods: capacity.quotaPods,
      nodePoolMaxPods: capacity.nodePoolMaxPods,
      ipHeadroomPods: capacity.ipHeadroomPods,
      budgetMaxPods: capacity.budgetMaxPods
    },
    signal: {
      state: signalState,
      currentReplicas: minReplicas,
      proposedReplicas: Math.min(maxReplicas, minReplicas + 1)
    },
    cluster: {
      spot: {
        onSpot: false,
        classAllowedOnSpot: false,
        stateful: false,
        shutdownSeconds: 30,
        effectiveGraceSeconds: 30,
        statefulBudgetSeconds: 60,
        standardNonGpuPoolPresent: true
      },
      reservation: { reserved: true, fallbackClassesListed: true },
      ip: { nodePoolMaxNodes: "20", podsPerNodeRange: "32", podRangeSize: "1024" },
      disruption: { allowedDisruptions: 1, unhealthyPodEviction: "IfHealthyBudget", barePods: 0 },
      canary: { enabled: true, analysisPerRevision: true, dynamicStableScale: true, trafficRouting: true },
      budget: {
        currency: "USD",
        projectedMaxSpendMinor: capacity.projectedSpend,
        tenantBudgetMinor: capacity.tenantBudget,
        overrunApproved: false
      },
      migAutoscalerEnabled: true,
      scalingEventsRetained: true,
      database: {
        talksToDatabase: false,
        perPodPoolSize: 5,
        dbConnectionBudget: 200,
        automatedVerticalScaleRequested: false,
        inScheduledMaintenanceWindow: false,
        operatorApprovalRecorded: false,
        storageAutoIncreaseLimit: "107374182400",
        usesTransactionPooler: true,
        requiresSessionState: false
      },
      ingestion: {
        backbone: "",
        topicPartitions: 0,
        consumerMaxReplicas: 0,
        consumerMinReplicas: 0,
        dualMetricConfigured: false,
        signal: "",
        deadLetterConfigured: false,
        limitToPartitionsWithLag: false,
        invalidOffsetDecided: false
      },
      serverless: {
        httpScaleToZero: false,
        behindInterceptor: false,
        coldStartSeconds: 0,
        coldStartBudgetSeconds: 0,
        toleratesReconnectStorm: false
      }
    }
  });

  const handleEvaluate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (maxReplicas < minReplicas) return;
    setBusy(true);
    const res = await api.evaluatePlan(token, buildInput());
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setLatest(res.data);
    setHistory((current) => [
      {
        id: `eval-${Date.now()}`,
        workload: `${namespace}/${workloadName}`,
        environment,
        minReplicas,
        maxReplicas,
        evaluation: res.data,
        evaluatedAt: new Date().toISOString()
      },
      ...current
    ]);
    setNotice({
      ok: res.data.allowed,
      text: res.data.allowed
        ? `Scaling plan allowed with 0 invariant violations.`
        : `Scaling plan denied with ${(res.data.violations ?? []).length} violation(s).`
    });
  };

  if (!token) {
    return <SignInRequired title="Sign in to evaluate autoscaling plans" onSignIn={onSignIn} />;
  }

  return (
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      <Paper withBorder p={16} w="100%">
        <Stack gap={8}>
          <SectionHeader title="Evaluate scaling plan against Autoscaling Invariants 01 to 21" />
          <form onSubmit={(e) => void handleEvaluate(e)}>
            <Stack gap={8}>
              <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={8} verticalSpacing={8}>
                <RefInput label="Namespace" description="Kubernetes namespace owning the workload" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
                <RefInput label="Workload name" description="Target deployment or stateful workload name" required value={workloadName} onChange={(e) => setWorkloadName(e.currentTarget.value)} />
                <AppSelect
                  searchable
                  label="Environment"
                  description="Determines minimum replica and zone availability floors"
                  value={environment}
                  onChange={(v) => setEnvironment((v as ScalingEnvironment) || "PRODUCTION")}
                  data={["PRODUCTION", "NON_PRODUCTION"]}
                />
                <AppSelect label="Tier" description="Criticality tier controlling disruption and redundancy rules" required allowDeselect={false} data={["TIER_0", "TIER_1", "TIER_2", "TIER_3"]} value={tier} onChange={(v) => setTier(v ?? "TIER_1")} />
                <AppSelect searchable label="Replica writer" description="Controller authorized to adjust replica counts" value={writer} onChange={(v) => setWriter((v as ReplicaWriter) || "HPA")} data={["HPA", "KEDA", "NONE"]} />
                <AppNumberInput showStepper label="Minimum replicas" description="Lower bound of running pods maintained at all times" min={0} value={minReplicas} onChange={(v) => setMinReplicas(Number(v) || 0)} />
                <AppNumberInput showStepper label="Maximum replicas" description="Upper bound of pods allowed during peak scaling" error={maxReplicas < minReplicas ? "Must be at least the minimum." : undefined} min={1} value={maxReplicas} onChange={(v) => setMaxReplicas(Number(v) || 1)} />
                <AppNumberInput showStepper label="Zones" description="Number of availability zones across which pods are spread" min={1} value={zones} onChange={(v) => setZones(Number(v) || 1)} />
                <AppSelect searchable label="Signal state" description="Whether autoscaling telemetry metrics are currently healthy" value={signalState} onChange={(v) => setSignalState((v as SignalState) || "AVAILABLE")} data={["AVAILABLE", "UNAVAILABLE"]} />
                <AppSelect searchable label="Vertical Pod Autoscaler mode" description="Controls automated CPU and memory request adjustments" value={vpaMode} onChange={(v) => setVpaMode((v as VPAMode) || "OFF")} data={["OFF", "RECOMMEND_ONLY", "IN_PLACE_OR_RECREATE"]} />
                {CAPACITY_FIELDS.map(([key, title]) => (
                  <AppNumberInput key={key} label={title} required min={0} allowDecimal={false} value={capacity[key]} onChange={(v) => setCapacity((current) => ({ ...current, [key]: String(v) }))} />
                ))}
              </SimpleGrid>
              <Group justify="space-between" align="center" wrap="wrap" gap={8}>
                <Group wrap="wrap" gap={16}>
                  <AppSwitch label="Scale to zero" description="Allow replicas to drop to zero when idle" checked={scaleToZero} onChange={(e) => setScaleToZero(e.currentTarget.checked)} />
                  <AppSwitch label="Synchronous API" description="Workload serves synchronous user-facing requests" checked={synchronousApi} onChange={(e) => setSynchronousApi(e.currentTarget.checked)} />
                  <AppSwitch label="Topology spread declared" description="Pod topology spread constraints are configured across zones" checked={topologySpreadDeclared} onChange={(e) => setTopologySpreadDeclared(e.currentTarget.checked)} />
                </Group>
                <AppButton type="submit" loading={busy}>Evaluate plan</AppButton>
              </Group>
            </Stack>
          </form>
        </Stack>
      </Paper>
      {latest && (
        <Paper withBorder p={16} w="100%">
          <Stack gap={8}>
            <SectionHeader
              title="Latest guardrail verdict"
              count={(latest.violations ?? []).length}
              badge={<Badge size="xs" color={latest.allowed ? "green" : "red"} variant="filled">{latest.allowed ? "ALLOWED" : "DENIED"}</Badge>}
            />
            {(latest.violations ?? []).length > 0 ? (
              <Table.ScrollContainer minWidth={640}>
                <Table>
                  <Table.Thead>
                    <Table.Tr>
                      <Table.Th>Invariant</Table.Th>
                      <Table.Th>Code</Table.Th>
                      <Table.Th>Severity</Table.Th>
                      <Table.Th>Message</Table.Th>
                    </Table.Tr>
                  </Table.Thead>
                  <Table.Tbody>
                    {(latest.violations ?? []).map((v) => (
                      <Table.Tr key={`${v.invariant}-${v.code}`}>
                        <Table.Td><Code className="tabular-nums">{v.invariant}</Code></Table.Td>
                        <Table.Td><Code>{v.code}</Code></Table.Td>
                        <Table.Td><Badge size="xs" color={v.severity === "PAGE" ? "red" : "orange"} variant="light">{v.severity}</Badge></Table.Td>
                        <Table.Td>{v.message}</Table.Td>
                      </Table.Tr>
                    ))}
                  </Table.Tbody>
                </Table>
              </Table.ScrollContainer>
            ) : (
              <Alert variant="light" color="green">0 invariant violations detected.</Alert>
            )}
          </Stack>
        </Paper>
      )}
      {history.length > 0 && (
        <Paper withBorder p={16} w="100%">
          <Stack gap={8}>
            <SectionHeader title="Evaluation history" count={history.length} />
            <Table.ScrollContainer minWidth={600}>
              <Table>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>Workload</Table.Th>
                    <Table.Th>Environment</Table.Th>
                    <Table.Th ta="right">Replicas</Table.Th>
                    <Table.Th>Verdict</Table.Th>
                    <Table.Th ta="right">Violations</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {history.map((item) => (
                    <Table.Tr key={item.id}>
                      <Table.Td>{item.workload}</Table.Td>
                      <Table.Td>{item.environment}</Table.Td>
                      <Table.Td ta="right" className="tabular-nums">{item.minReplicas}..{item.maxReplicas}</Table.Td>
                      <Table.Td><Badge size="xs" color={item.evaluation.allowed ? "green" : "red"} variant="dot">{item.evaluation.allowed ? "ALLOWED" : "DENIED"}</Badge></Table.Td>
                      <Table.Td ta="right" className="tabular-nums">{(item.evaluation.violations ?? []).length}</Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          </Stack>
        </Paper>
      )}
    </Stack>
  );
}
