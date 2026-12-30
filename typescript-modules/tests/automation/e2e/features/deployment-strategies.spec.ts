import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "deployment-strategies", "Deployment strategies");

const PLAN_NUMBERS = [["Initial traffic weight (%)", "10"], ["Pause between steps (seconds)", "30"], ["Failure threshold", "0.1"], ["Minimum samples", "1"], ["Replicas", "1"]] as const;

test("create a rollout plan and see it in the list and the API", async ({ page }) => {
  const j = await open(page);
  const name = unique("e2e-plan");
  await j.field("Plan name").fill(name);
  for (const [label, value] of PLAN_NUMBERS) await j.field(label).fill(value);
  await j.field("Metrics").fill("error_rate");
  await page.keyboard.press("Enter");
  await j.submit(j.button("Create plan"), /deployment-strategies\/plans$/);
  await expect(j.main.getByText(name).first()).toBeVisible();
  expect(JSON.stringify(await j.api("/api/v1/deployment-strategies/plans"))).toContain(name);
  j.done();
});

test("Create plan: empty and out-of-range input is blocked", async ({ page }) => {
  const j = await open(page);
  await j.field("Plan name").fill("");
  await j.expectBlocked("Create rollout plan (empty name)", j.button("Create plan"), { "Plan name": j.field("Plan name") });
  await j.field("Plan name").fill(unique("e2e-bad"));
  await j.field("Initial traffic weight (%)").fill("500");
  await j.expectBlocked("Create rollout plan (weight 500%)", j.button("Create plan"), { "Initial traffic weight (%)": j.field("Initial traffic weight (%)") });
  j.done();
});

test("Start progressive rollout: empty form is blocked", async ({ page }) => {
  const j = await open(page);
  await j.expectBlocked("Start progressive rollout", j.button("Start rollout"), { "Rollout plan": j.field("Rollout plan") });
  j.done();
});

test.fixme("start a canary and promote it: needs a deployment run created by this test (image build not allowed here)", () => {});
