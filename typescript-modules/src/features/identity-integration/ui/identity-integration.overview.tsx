/**
 * Blueprint: the identity-integration overview: cards over the feature's existing read APIs.
 */
"use client";

import { IconKey, IconMailForward, IconUsers } from "@tabler/icons-react";
import { SummaryCard, unwrap, type Summary, type Tone, OverviewGrid } from "../../../shared/ui/watch-card";
import { label } from "../../../shared/utils.plain";
import { IdentityIntegrationHttpAdapter, type Member, type UserStatus } from "../adapter/identity-integration.adapter";

const api = (baseUrl: string) => new IdentityIntegrationHttpAdapter(baseUrl);

const USER_TONE: Record<UserStatus, Tone> = { PENDING_APPROVAL: "yellow", ACTIVE: "green", SUSPENDED: "red" };
const memberItem = (m: Member) => ({ key: m.id, name: m.displayName || m.email, state: label(m.status), tone: USER_TONE[m.status], value: (m.roles ?? []).join(", ") });

async function members(token: string, baseUrl: string): Promise<Summary> {
  const rows = await unwrap(api(baseUrl).listMembers(token, {}));
  return { unit: "members", items: rows.map(memberItem) };
}

async function invites(token: string, baseUrl: string): Promise<Summary> {
  const rows = await unwrap(api(baseUrl).listInvites(token));
  return { unit: "open invites", items: rows.map((i) => ({ key: i.id, name: i.email, value: i.role })) };
}

async function issuers(token: string, baseUrl: string): Promise<Summary> {
  const rows = await unwrap(api(baseUrl).listIssuers(token));
  return { unit: "identity issuers", items: rows.map((i) => ({ key: i.id, name: i.issuerUrl, state: i.mfaRequiredProd ? "MFA in production" : "MFA not required", tone: i.mfaRequiredProd ? "green" : "yellow" })) };
}

export function IdentityOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const card = { token, baseUrl };
  const openConsole = () => open("identity-integration");
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Members" icon={<IconUsers size={16} aria-hidden="true" />} sub="People in this organisation by status" load={members} action="Manage members" onAction={openConsole} />
      <SummaryCard {...card} title="Issuers" icon={<IconKey size={16} aria-hidden="true" />} sub="Sign-in providers and their MFA rule" load={issuers} action="Open console" onAction={openConsole} />
      <SummaryCard {...card} title="Invites" icon={<IconMailForward size={16} aria-hidden="true" />} sub="Invites not yet accepted" load={invites} action="Open console" onAction={openConsole} />
    </OverviewGrid>
  );
}
