import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "rollouts", "Application rollouts");

test("rollouts page loads with real plans and clusters", async ({ page }) => {
  const j = await open(page);
  await expect(j.field("Cluster ID")).toHaveValue(/\S/);
  await j.api("/api/v1/deployment-strategies/plans");
  await j.api("/api/v1/clusters");
  j.done();
});

test("Start app rollout: empty form is blocked and fields are marked", async ({ page }) => {
  const j = await open(page);
  const names = ["Plan", "Environment", "Namespace", "Workload name", "Target image"];
  await j.expectBlocked("Start app rollout", j.button("Start app rollout"), Object.fromEntries(names.map((n) => [n, j.field(n)])));
  j.done();
});

test("Load rollouts: empty application ID is blocked", async ({ page }) => {
  const j = await open(page);
  await j.expectBlocked("Load rollouts", j.button("Load rollouts"), { "Application ID": j.field("Application ID") });
  j.done();
});

test.fixme("start an application rollout: needs an application on a mesh cluster with saved mesh settings and an image built for it; none exists and tests may not build", () => {});
