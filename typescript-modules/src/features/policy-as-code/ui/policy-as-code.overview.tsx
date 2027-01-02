/**
 * Blueprint: the policy-as-code overview: cards over the feature's existing read APIs.
 */
"use client";

import { IconAlertOctagon, IconGavel } from "@tabler/icons-react";
import { SummaryCard, unwrap, type Summary, type Tone, OverviewGrid } from "../../../shared/ui/watch-card";
import { label } from "../../../shared/utils.plain";
import { PolicyAsCodeHttpAdapter, type PolicyLifecycleState, type PolicySeverity } from "../adapter/policy-as-code.adapter";
import { allPages } from "../../../shared/utils.pages";
import { authHeaders } from "../../../shared/utils.live";

const STATE_TONE: Record<PolicyLifecycleState, Tone> = { DRAFT: "gray", CI_ONLY: "blue", AUDIT: "blue", WARN: "yellow", DENY: "green", ROLLED_BACK: "red", RETIRED: "gray" };
const SEVERITY_TONE: Record<PolicySeverity, Tone> = { CRITICAL: "red", HIGH: "yellow", MEDIUM: "blue", ADVISORY: "gray" };

async function list(token: string, baseUrl: string) {
  const api = new PolicyAsCodeHttpAdapter(baseUrl);
  const tenant = authHeaders(token)["X-Tenant-ID"] ?? "";
  return (await unwrap(allPages((cursor) => api.listPolicies(token, tenant, cursor)))).items;
}

async function enforcement(token: string, baseUrl: string): Promise<Summary> {
  const rows = await list(token, baseUrl);
  return { unit: "policies", items: rows.map((p) => ({ key: p.ID, name: p.Name, state: label(p.LifecycleState), tone: STATE_TONE[p.LifecycleState] })) };
}

async function severity(token: string, baseUrl: string): Promise<Summary> {
  const rows = await list(token, baseUrl);
  return { unit: "policies", items: rows.map((p) => ({ key: p.ID, name: p.Name, state: label(p.Severity), tone: SEVERITY_TONE[p.Severity], value: p.EnforcementPoint })) };
}

export function PolicyOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const card = { token, baseUrl };
  const openConsole = () => open("policy-as-code");
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Enforcement" icon={<IconGavel size={16} aria-hidden="true" />} sub="Lifecycle stage of each policy" load={enforcement} action="Open console" onAction={openConsole} />
      <SummaryCard {...card} title="Severity" icon={<IconAlertOctagon size={16} aria-hidden="true" />} sub="Severity and enforcement point" load={severity} action="Open console" onAction={openConsole} />
    </OverviewGrid>
  );
}
