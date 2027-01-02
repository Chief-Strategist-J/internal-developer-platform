/**
 * Blueprint: overview of net published cost of the latest invoice month; currencies are never added together.
 * Invariants: only API or saved values are shown; each card loads and fails on its own.
 */
"use client";

import { useCallback } from "react";
import { IconCash, IconUsers } from "@tabler/icons-react";
import { CardButton, Hero, OverviewGrid, ShortList, unwrap, useCardLoad, WatchCard } from "../../../shared/ui/watch-card";
import { CostAllocationHttpAdapter, type StatementLine } from "../adapter/cost-allocation.adapter";

/** Minor units to text; the currency itself says how many decimals it has. */
export function money(minor: bigint, currency: string): string {
  const format = new Intl.NumberFormat("en-US", { style: "currency", currency });
  return format.format(Number(minor) / 10 ** (format.resolvedOptions().maximumFractionDigits ?? 0));
}

/** Net cost of the latest invoice month, by key. Currencies are never added together. */
export function latestMonth(lines: readonly StatementLine[], key: (line: StatementLine) => string) {
  const month = lines.reduce((latest, l) => (l.invoiceMonth > latest ? l.invoiceMonth : latest), "");
  const totals = new Map<string, { name: string; currency: string; net: bigint }>();
  for (const l of lines.filter((x) => x.invoiceMonth === month)) {
    const id = `${key(l)} ${l.currency}`;
    totals.set(id, { name: key(l), currency: l.currency, net: (totals.get(id)?.net ?? BigInt(0)) + BigInt(l.netMinor) });
  }
  return { month, totals: [...totals.values()].sort((a, b) => (a.net < b.net ? 1 : a.net > b.net ? -1 : 0)) };
}

export function CostOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const load = useCardLoad(["cost-allocation.overview:1", baseUrl, token].join("|"), useCallback(() => unwrap(new CostAllocationHttpAdapter(baseUrl).listPublishedLines(token)), [baseUrl, token]));
  const card = (title: string, icon: React.ReactNode, key: (l: StatementLine) => string, action: string, headline: boolean) => (
    <WatchCard title={title} icon={icon} load={load}>
      {(lines) => {
        const { month, totals } = latestMonth(lines, key);
        const whole = latestMonth(lines, () => "total").totals;
        return (
          <>
            {headline && <Hero value={whole.length ? whole.map((t) => money(t.net, t.currency)).join(" + ") : "Unknown"} caption={month ? `net, invoice ${month}` : "no published statement"} />}
            <ShortList empty="No published statement lines." rows={totals.map((t) => ({ key: `${t.name} ${t.currency}`, label: t.name || "Unassigned", value: money(t.net, t.currency) }))} />
            <CardButton onClick={() => open("cost-allocation")}>{action}</CardButton>
          </>
        );
      }}
    </WatchCard>
  );
  return (
    <OverviewGrid>
      {card("Published cost", <IconCash size={16} aria-hidden="true" />, (l) => l.kind, "Run an allocation", true)}
      {card("By cost center", <IconUsers size={16} aria-hidden="true" />, (l) => l.costCenter, "Open statement", false)}
    </OverviewGrid>
  );
}
