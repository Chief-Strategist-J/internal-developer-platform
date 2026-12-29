import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "automated-rollback", "Automated rollback");

test("reasons and rollback history load and match the API", async ({ page }) => {
  const j = await open(page);
  await expect(j.field("Deployment")).toBeVisible();
  await j.api("/api/v1/automated-rollback/rollbacks/reasons");
  await j.api("/api/v1/automated-rollback/rollbacks");
  await j.tab(/^Settings/);
  await j.tab("History");
  j.done();
});

test("Roll back: empty form is blocked and fields are marked", async ({ page }) => {
  const j = await open(page);
  await j.expectBlocked("Roll back now", j.button("Roll back"), { Deployment: j.field("Deployment"), Reason: j.field("Reason") });
  j.done();
});

test("Roll back (manual entry): empty form is blocked", async ({ page }) => {
  const j = await open(page);
  await j.button("Enter the details manually").click();
  await expect(j.button("Roll back")).toBeDisabled();
  await j.expectBlocked("Roll back now (manual)", j.button("Roll back"), { Reason: j.field("Reason") });
  j.done();
});

test("Settings: a negative number is shown as wrong", async ({ page }) => {
  const j = await open(page);
  await j.tab(/^Settings/);
  const numbers = j.main.locator('input[inputmode="numeric"]:enabled, input[inputmode="decimal"]:enabled, input[type="number"]:enabled');
  await expect(numbers.first(), "no editable numeric setting is shown").toBeVisible();
  await j.expectInlineError("Rollback settings", numbers.first(), "first numeric setting", "-1");
  j.done();
});

test.fixme("roll back a release and verify it: needs a deployment created by this test, which requires an image build (not allowed here); covered only by deploy-chain.spec.ts", () => {});
