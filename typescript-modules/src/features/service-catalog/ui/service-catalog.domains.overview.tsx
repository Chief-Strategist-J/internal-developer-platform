/**
 * Blueprint: domains overview: domain status and ownership checks.
 */
"use client";

import { IconShieldCheck, IconWorld } from "@tabler/icons-react";
import { NETWORK_ENDPOINTS } from "../../../shared/constants/network.constants";
import { SummaryCard, OverviewGrid, ratio, type OverviewPageProps } from "../../../shared/ui/watch-card";
import { httpError } from "../../../shared/errors/problem";
import { authHeaders } from "../../../shared/utils.live";
import { fetchAllPages } from "../../../shared/utils.pages";
import type { NetworkDomainModel } from "../models/service-catalog.domains.model";

async function list(token: string, baseUrl: string): Promise<NetworkDomainModel[]> {
  const { response, body } = await fetchAllPages(`${baseUrl}${NETWORK_ENDPOINTS.domains}`, { headers: authHeaders(token) });
  if (!response.ok) throw httpError(response.status, body, body?.detail ?? `Request failed: HTTP ${response.status}`);
  return body?.data?.items ?? body?.data ?? [];
}

const domains = async (token: string, baseUrl: string) => {
  const found = await list(token, baseUrl);
  return { headline: String(found.length), unit: "domains", states: found.map((d) => d.status), items: found.map((d) => ({ name: d.hostname, detail: d.environment, state: d.status })) };
};

const verification = async (token: string, baseUrl: string) => {
  const found = (await list(token, baseUrl)).filter((d) => d.verification);
  return { headline: ratio(found.filter((d) => d.verification!.status === "VERIFIED").length, found.length), unit: "ownership verified", states: found.map((d) => d.verification!.status), items: found.filter((d) => d.verification!.status !== "VERIFIED").map((d) => ({ name: d.hostname, state: d.verification!.status })) };
};

export function DomainsOverview({ token, baseUrl, open }: Readonly<OverviewPageProps>) {
  const card = { token, baseUrl, onAction: () => open("domains") };
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Domains" icon={<IconWorld size={16} aria-hidden="true" />} load={domains} action="Manage domains" />
      <SummaryCard {...card} title="Verification" icon={<IconShieldCheck size={16} aria-hidden="true" />} load={verification} action="Verify domains" />
    </OverviewGrid>
  );
}
