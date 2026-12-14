"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useMemo, useState } from "react";
import { Alert, Badge, Button, Code, Group, NumberInput, Paper, Select, SimpleGrid, Stack, Switch, Table, TextInput, Title } from "@mantine/core";
import {
  AutoscalingHttpAdapter,
  EvaluatePlanInput,
  ReplicaWriter,
  ScalingEnvironment,
  ScalingEvaluationModel,
  SignalState,
  VPAMode
} from "../adapter/autoscaling.adapter";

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

  const [namespace, setNamespace] = useState("payments");
  const [workloadName, setWorkloadName] = useState("payments-api");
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
  const [projectedSpend, setProjectedSpend] = useState(40000);
  const [tenantBudget, setTenantBudget] = useState(100000);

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
      requests: { cpuMilli: "250", memoryBytes: "536870912" },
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
      quotaCpuMilli: "64000",
      quotaPods: "64",
      nodePoolMaxPods: "100",
      ipHeadroomPods: "100",
      budgetMaxPods: "40"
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
        projectedMaxSpendMinor: String(Math.max(0, projectedSpend)),
        tenantBudgetMinor: String(Math.max(0, tenantBudget)),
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
        : `Scaling plan denied with ${res.data.violations.length} violation(s).`
    });
  };

  if (!token) {
    return <SignInRequired title="Sign in to evaluate autoscaling plans" onSignIn={onSignIn} />;
  }

  return (
    <Stack>
      {notice && (
        <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>Evaluate scaling plan against AS-INV-01..21</Title>
          <form onSubmit={(e) => void handleEvaluate(e)}>
            <Stack gap="sm">
              <SimpleGrid cols={{ base: 1, sm: 2, md: 4 }}>
                <RefInput label="Namespace" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
                <RefInput label="Workload name" required value={workloadName} onChange={(e) => setWorkloadName(e.currentTarget.value)} />
                <Select
                  label="Environment"
                  value={environment}
                  onChange={(v) => setEnvironment((v as ScalingEnvironment) || "PRODUCTION")}
                  data={["PRODUCTION", "NON_PRODUCTION"]}
                />
                <TextInput label="Tier" required value={tier} onChange={(e) => setTier(e.currentTarget.value)} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 2, sm: 3, md: 5 }}>
                <Select label="Replica writer" value={writer} onChange={(v) => setWriter((v as ReplicaWriter) || "HPA")} data={["HPA", "KEDA", "NONE"]} />
                <NumberInput label="Min replicas" min={0} value={minReplicas} onChange={(v) => setMinReplicas(Number(v) || 0)} />
                <NumberInput label="Max replicas" min={1} value={maxReplicas} onChange={(v) => setMaxReplicas(Number(v) || 1)} />
                <NumberInput label="Zones" min={1} value={zones} onChange={(v) => setZones(Number(v) || 1)} />
                <Select label="Signal state" value={signalState} onChange={(v) => setSignalState((v as SignalState) || "AVAILABLE")} data={["AVAILABLE", "UNAVAILABLE"]} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 3 }}>
                <Select label="VPA mode" value={vpaMode} onChange={(v) => setVpaMode((v as VPAMode) || "OFF")} data={["OFF", "RECOMMEND_ONLY", "IN_PLACE_OR_RECREATE"]} />
                <NumberInput label="Projected spend (minor units)" min={0} value={projectedSpend} onChange={(v) => setProjectedSpend(Number(v) || 0)} />
                <NumberInput label="Tenant budget (minor units)" min={0} value={tenantBudget} onChange={(v) => setTenantBudget(Number(v) || 0)} />
              </SimpleGrid>
              <Group wrap="wrap" gap="md">
                <Switch label="Scale to zero" checked={scaleToZero} onChange={(e) => setScaleToZero(e.currentTarget.checked)} />
                <Switch label="Synchronous API" checked={synchronousApi} onChange={(e) => setSynchronousApi(e.currentTarget.checked)} />
                <Switch label="Topology spread declared" checked={topologySpreadDeclared} onChange={(e) => setTopologySpreadDeclared(e.currentTarget.checked)} />
              </Group>
              <Group justify="flex-end">
                <Button type="submit" loading={busy}>Evaluate plan</Button>
              </Group>
            </Stack>
          </form>
        </Stack>
      </Paper>
      {latest && (
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Group justify="space-between" wrap="wrap" gap="sm">
              <Title order={4}>Latest guardrail verdict</Title>
              <Badge size="xs" color={latest.allowed ? "green" : "red"} variant="filled">{latest.allowed ? "ALLOWED" : "DENIED"}</Badge>
            </Group>
            {latest.violations.length > 0 ? (
              <Table.ScrollContainer minWidth={640}>
                <Table striped>
                  <Table.Thead>
                    <Table.Tr><Table.Th>Invariant</Table.Th><Table.Th>Code</Table.Th><Table.Th>Severity</Table.Th><Table.Th>Message</Table.Th></Table.Tr>
                  </Table.Thead>
                  <Table.Tbody>
                    {latest.violations.map((v) => (
                      <Table.Tr key={`${v.invariant}-${v.code}`}>
                        <Table.Td><Code>{v.invariant}</Code></Table.Td>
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
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={4}>Evaluation history ({history.length})</Title>
            <Table.ScrollContainer minWidth={600}>
              <Table striped>
                <Table.Thead>
                  <Table.Tr><Table.Th>Workload</Table.Th><Table.Th>Env</Table.Th><Table.Th ta="right">Replicas</Table.Th><Table.Th>Verdict</Table.Th><Table.Th ta="right">Violations</Table.Th></Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {history.map((item) => (
                    <Table.Tr key={item.id}>
                      <Table.Td>{item.workload}</Table.Td>
                      <Table.Td>{item.environment}</Table.Td>
                      <Table.Td ta="right" style={{ fontVariantNumeric: "tabular-nums" }}>{item.minReplicas}..{item.maxReplicas}</Table.Td>
                      <Table.Td><Badge size="xs" color={item.evaluation.allowed ? "green" : "red"} variant="dot">{item.evaluation.allowed ? "ALLOWED" : "DENIED"}</Badge></Table.Td>
                      <Table.Td ta="right" style={{ fontVariantNumeric: "tabular-nums" }}>{item.evaluation.violations.length}</Table.Td>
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
