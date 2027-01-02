/**
 * Blueprint: the role-based-access-control overview: cards over the feature's existing read APIs.
 */
"use client";

import { IconShieldLock, IconUserQuestion, IconUserShield } from "@tabler/icons-react";
import { SummaryCard, unwrap, type Summary, utcStamp, OverviewGrid } from "../../../shared/ui/watch-card";
import { label, tone } from "../../../shared/utils.plain";
import { RoleBasedAccessControlHttpAdapter } from "../adapter/role-based-access-control.adapter";

const api = (baseUrl: string) => new RoleBasedAccessControlHttpAdapter(baseUrl);

async function requests(token: string, baseUrl: string): Promise<Summary> {
  const rows = await unwrap(api(baseUrl).listAccessRequests("PENDING", token));
  return { unit: "requests waiting", items: rows.map((r) => ({ key: r.id, name: `${r.requesterId} asks for ${r.roleName}`, state: label(r.status), tone: "yellow", value: utcStamp(r.createdAt) })) };
}

async function roles(token: string, baseUrl: string): Promise<Summary> {
  const matrix = await unwrap(api(baseUrl).getRoleMatrix(token));
  return { unit: "roles", items: (matrix.roles ?? []).map((r) => ({ key: r.name, name: r.displayName, state: r.builtIn ? "Built in" : "Custom", tone: r.builtIn ? "gray" : "blue", value: `${(r.holders ?? []).length} holders` })) };
}

async function guests(token: string, baseUrl: string): Promise<Summary> {
  const rows = await unwrap(api(baseUrl).listGuests(token));
  return { unit: "guest grants", items: rows.map((g) => ({ key: g.id, name: `${g.subjectId} · ${g.role}`, state: label(g.status), tone: tone(g.status), value: utcStamp(g.expiresAt) })) };
}

export function AccessOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const card = { token, baseUrl };
  const openConsole = () => open("role-based-access-control");
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Access requests" icon={<IconUserQuestion size={16} aria-hidden="true" />} sub="Pending requests, times in UTC" load={requests} action="Review requests" onAction={openConsole} />
      <SummaryCard {...card} title="Roles" icon={<IconShieldLock size={16} aria-hidden="true" />} sub="Roles and how many hold each" load={roles} action="Open role matrix" onAction={openConsole} />
      <SummaryCard {...card} title="Guest access" icon={<IconUserShield size={16} aria-hidden="true" />} sub="Temporary grants and when they end" load={guests} action="Open console" onAction={openConsole} />
    </OverviewGrid>
  );
}
