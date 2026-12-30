import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "infrastructure-as-code", "Infrastructure as code");

test("modules, runs and cost load and match the API", async ({ page }) => {
  const j = await open(page);
  await page.waitForLoadState("networkidle");
  await j.api("/api/v1/iac/modules");
  await j.api("/api/v1/iac/runs");
  j.done();
});

test("the active source-control connection is usable for IaC", async ({ page }) => {
  const j = await open(page);
  expect(JSON.stringify(await j.api("/api/v1/source-control/connections"))).toMatch(/active/i);
  await expect(j.main.getByText("GitHub: Not connected"), "Source control has an active GitHub connection but IaC shows none").toBeHidden();
  j.done();
});

test("preview a plan and create a run", async ({ page }) => {
  const j = await open(page);
  const before = JSON.stringify(await j.api("/api/v1/iac/runs"));
  await j.pick(j.field("Module"));
  await j.pick(j.field("Cloud"));
  await j.pick(j.field("Environment"));
  await j.submit(j.button("Preview plan"), /iac/);
  await j.submit(j.button("Create run"), /iac\/runs/);
  expect(JSON.stringify(await j.api("/api/v1/iac/runs"))).not.toBe(before);
  j.done();
});

test("Plan and repository forms: empty input is blocked", async ({ page }) => {
  const j = await open(page);
  // The only active connection is chosen for the person, so it is not an empty field.
  await expect(j.field("GitHub / GitLab connection")).toHaveValue(/\S/);
  await j.expectBlocked("Register IaC repository", j.button("Register IaC repository"), { "Owner or group": j.field("Owner or group") });
  await j.expectBlocked("Create run", j.button("Create run"), { Module: j.field("Module"), Cloud: j.field("Cloud"), Environment: j.field("Environment") });
  j.done();
});

test("Budget settings: negative values are shown as wrong", async ({ page }) => {
  const j = await open(page);
  for (const name of ["Monthly budget (United States Dollars)", "Approval threshold (United States Dollars)"]) {
    await j.expectInlineError("Budget & approval threshold", j.field(name), name, "-1");
  }
  j.done();
});
