/**
 * Blueprint: the environment-management overview: cards over the feature's existing read APIs.
 */
"use client";

import { IconArrowsExchange, IconCategory, IconStack2 } from "@tabler/icons-react";
import { SummaryCard, unwrap, type Summary, type Tone, OverviewGrid } from "../../../shared/ui/watch-card";
import { label } from "../../../shared/utils.plain";
import { EnvironmentManagementHttpAdapter, type EnvironmentState, type FlowState } from "../adapter/environment-management.adapter";

const ENV_TONE: Record<EnvironmentState, Tone> = { REQUESTED: "blue", PENDING_APPROVAL: "yellow", ADOPTING: "blue", ADOPTION_BLOCKED: "red", PROVISIONING: "blue", READY: "green", FAILED_NEEDS_HUMAN: "red", TEARING_DOWN: "yellow", RETIRING: "yellow", RETIRED: "gray" };
const FLOW_TONE: Record<FlowState, Tone> = { PENDING_APPROVAL: "yellow", DRY_RUN_SOAK: "blue", ACTIVE: "green", EXPIRING_WARNED: "yellow", REVOKED: "gray", EXPIRED: "gray" };

const api = (baseUrl: string) => new EnvironmentManagementHttpAdapter(baseUrl);

async function environments(token: string, baseUrl: string): Promise<Summary> {
  const rows = await unwrap(api(baseUrl).listEnvironments(token));
  return { unit: "environments", items: rows.map((e) => ({ key: e.env_uid, name: `${e.app_ref} · ${e.type_ref}`, state: label(e.state), tone: ENV_TONE[e.state] })) };
}

async function types(token: string, baseUrl: string): Promise<Summary> {
  const rows = await unwrap(api(baseUrl).listEnvTypes(token));
  return { unit: "environment types", items: rows.map((t) => ({ key: t.id, name: t.name, value: t.class_ref })) };
}

async function flows(token: string, baseUrl: string): Promise<Summary> {
  const rows = await unwrap(api(baseUrl).listFlows(token));
  return { unit: "cross-environment flows", items: rows.map((f) => ({ key: f.id, name: `${f.source_env} to ${f.target_env}`, state: label(f.state), tone: FLOW_TONE[f.state] })) };
}

export function EnvironmentOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const card = { token, baseUrl };
  const openConsole = () => open("environment-management");
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Environments" icon={<IconStack2 size={16} aria-hidden="true" />} sub="Lifecycle state of each environment" load={environments} action="Open console" onAction={openConsole} />
      <SummaryCard {...card} title="Flows" icon={<IconArrowsExchange size={16} aria-hidden="true" />} sub="Traffic and data allowed between environments" load={flows} action="Manage flows" onAction={openConsole} />
      <SummaryCard {...card} title="Environment types" icon={<IconCategory size={16} aria-hidden="true" />} sub="Types you can create, with their class" load={types} action="Open console" onAction={openConsole} />
    </OverviewGrid>
  );
}
