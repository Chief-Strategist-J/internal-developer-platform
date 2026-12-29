import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "environment-management", "Environments");

test("dry-run, create, verify and retire an environment", async ({ page }) => {
  const j = await open(page);
  const app = unique("e2e-env-app");
  await j.field("Application reference").fill(app);
  await page.keyboard.press("Tab");
  await j.field("Allowed regions").click();
  if (await page.getByRole("option").first().isVisible()) await page.getByRole("option").first().click();
  await page.keyboard.press("Escape");
  await j.submit(j.button("Dry-run plan"), /environment|projects/);
  await j.submit(j.button("Create environment"), /environment|projects/);
  await expect(j.main.getByText(app).first()).toBeVisible();
  const row = j.main.getByRole("row", { name: new RegExp(app) });
  await j.submit(row.getByRole("button", { name: "Verify" }), /verify/);
  await j.submit(row.getByRole("button", { name: "Retire" }), /retire|environment/);
  j.done();
});

test("Create environment: empty and bad input is blocked", async ({ page }) => {
  const j = await open(page);
  await j.expectBlocked("Plan or create environment (empty)", j.button("Create environment"), { "Application reference": j.field("Application reference"), "Allowed regions": j.field("Allowed regions") });
  await j.field("Application reference").fill("Bad Name !!");
  await j.expectBlocked("Plan or create environment (bad name)", j.button("Create environment"), { "Application reference": j.field("Application reference") });
  j.done();
});

test("Onboard project and cross-environment flow: empty form is blocked", async ({ page }) => {
  const j = await open(page);
  await j.expectBlocked("Onboard Google Cloud project", j.button("Initialize project"), { "Google Cloud project ID": j.field("Google Cloud project ID") });
  await j.expectBlocked("Request cross-environment flow", j.button("Request flow"), { "Source environment": j.field("Source environment"), "Target environment": j.field("Target environment") });
  j.done();
});
