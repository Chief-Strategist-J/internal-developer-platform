import assert from "node:assert/strict";
import test from "node:test";
import type { StatementLine } from "../adapter/cost-allocation.adapter";
import { latestMonth, money } from "../ui/cost-allocation.overview";

const line = (invoiceMonth: string, netMinor: string, currency: string) => ({ invoiceMonth, netMinor, currency }) as StatementLine;

test("latestMonth totals only the newest month and keeps currencies apart", () => {
  const { month, totals } = latestMonth([line("2026-11", "900", "USD"), line("2026-12", "100", "USD"), line("2026-12", "250", "USD"), line("2026-12", "500", "JPY")], () => "all");
  assert.equal(month, "2026-12");
  assert.deepEqual(totals.map((t) => [t.currency, String(t.net)]), [["JPY", "500"], ["USD", "350"]]);
  assert.equal(money(BigInt(350), "USD"), "$3.50");
  assert.equal(money(BigInt(500), "JPY"), "¥500");
});
