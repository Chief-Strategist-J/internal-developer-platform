import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "disaster-recovery", "Disaster recovery");

test("create a plan, declare an incident and fail over (simulated)", async ({ page }) => {
  const j = await open(page);
  const name = unique("e2e-dr");
  await j.field("Plan name").fill(name);
  await page.keyboard.press("Tab");
  await j.submit(j.button("Create Disaster Recovery plan"), /dr\/plans/);
  await expect(j.main.getByText(name).first()).toBeVisible();
  expect(JSON.stringify(await j.api("/api/v1/dr/plans"))).toContain(name);
  await j.pick(j.field("Plan"), new RegExp(name));
  await j.field("Evidence link").fill(`https://example.com/${name}`);
  await j.submit(j.button("Declare incident"), /incidents/);
  expect(JSON.stringify(await j.api("/api/v1/incidents"))).toContain(name);
  await j.pick(j.field("Incident ID"));
  await j.submit(j.button("Initiate failover"), /failover/);
  j.done();
});

test("Declarer is prefilled with the signed-in person", async ({ page }) => {
  const j = await open(page);
  await expect(j.field("Declarer"), "Declarer is prefilled with the identity provider address, not the person").not.toHaveValue(/^https?:/);
  j.done();
});

test("Create plan, declare and failover: empty and bad input is blocked", async ({ page }) => {
  const j = await open(page);
  await j.field("Plan name").fill("");
  await j.expectBlocked("Create DR plan", j.button("Create Disaster Recovery plan"), { "Plan name": j.field("Plan name") });
  await j.expectBlocked("Declare incident (empty)", j.button("Declare incident"), { Plan: j.field("Plan"), "Evidence link": j.field("Evidence link") });
  await j.field("Evidence link").fill("not a link");
  await j.expectBlocked("Declare incident (bad link)", j.button("Declare incident"), { "Evidence link": j.field("Evidence link") });
  await j.expectBlocked("Initiate failover", j.button("Initiate failover"), { "Incident ID": j.field("Incident ID") });
  j.done();
});
