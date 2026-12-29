import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "slo-management", "Service Level Objectives");

const open = () => portal.open("slo-management", "Service Level Objectives");

test("slo: create an objective, see it, check the gate, delete it", async () => {
  await open();
  const id = stamp();
  const form = portal.form("Create objective");
  await portal.field(form, "Service Level Objective name").fill(id);
  for (const label of ["Service", "Namespace", "Owner group"]) {
    const input = form.getByRole("textbox", { name: label, exact: true });
    await input.fill(label === "Namespace" ? "dev" : id);
    await input.press("Tab");
  }
  await portal.submit("Create objective", /^\/api\/v1\/slo-management\//);
  const row = portal.page.getByRole("row").filter({ hasText: id });
  await expect(row).toBeVisible();
  expect(JSON.stringify(await portal.api("/api/v1/slo-management/slos"))).toContain(id);

  await portal.field(portal.page, "Service name").fill(id);
  await portal.submit("Check gate", /^\/api\/v1\/slo-management\//);

  await row.getByRole("button", { name: /Delete|Remove|Retire/ }).click();
  await portal.confirmIfAsked();
  await expect(row).toHaveCount(0);
});

for (const button of ["Create objective", "Issue override"]) {
  test(`slo: "${button}" refuses empty`, async () => { await open(); await portal.rejects(button); });
}
test("slo: create refuses a target above one million and a zero window", async () => {
  await open();
  const form = portal.form("Create objective");
  await portal.field(form, "Service Level Objective name").fill(stamp());
  for (const label of ["Service", "Namespace", "Owner group"]) await form.getByRole("textbox", { name: label, exact: true }).fill("e2e");
  await portal.rejects("Create objective", { "Target (parts per million)": "2000000", "Window (days)": "0" });
});
test.fixme("slo: enforce gate, issue a freeze override, generate a scorecard", () => {
  // Not exercised: they write gate audits and overrides for real services, and scorecards cover the whole tenant.
});
