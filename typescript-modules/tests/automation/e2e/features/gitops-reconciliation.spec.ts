import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "gitops-reconciliation", "GitOps Reconciliation");

test("dry-run sync of an Argo CD application is recorded", async ({ page }) => {
  const j = await open(page);
  await j.pick(j.field("Application name"), "demo-service");
  await expect(j.main.getByRole("checkbox", { name: /Dry run/ }).or(j.main.getByRole("switch", { name: /Dry run/ }))).toBeChecked();
  await j.submit(j.button("Trigger sync"), /reconciliations/);
  await expect(j.main.getByText("demo-service").first()).toBeVisible();
  expect(JSON.stringify(await j.api("/api/v1/reconciliations"))).toContain("demo-service");
  j.done();
});

test("Trigger sync: empty form is blocked and fields are marked", async ({ page }) => {
  const j = await open(page);
  await j.field("Target revision").fill("");
  await j.expectBlocked("Trigger GitOps reconciliation", j.button("Trigger sync"), { "Application name": j.field("Application name"), "Target revision": j.field("Target revision") });
  j.done();
});

test("Fleet ring rollout: empty form is blocked and fields are marked", async ({ page }) => {
  const j = await open(page);
  await j.expectBlocked("Fleet ring rollout", j.button("Run fleet rollout"), { "Application name": j.field("Application name", j.main, 1), "Target revision": j.field("Target revision", j.main, 1) });
  j.done();
});

test.fixme("live (non dry-run) sync and fleet rollout: they change an existing Argo CD application; no application owned by this test exists", () => {});
