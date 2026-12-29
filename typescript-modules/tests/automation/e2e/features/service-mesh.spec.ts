import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "mesh", "Mesh");

test("load the cluster and show mesh details on every tab", async ({ page }) => {
  const j = await open(page);
  await j.button("Load cluster").click();
  for (const name of ["Cluster", "Namespaces", "Services", "Observability"]) {
    await j.tab(name);
    await page.waitForLoadState("networkidle");
    await expect.soft(j.main.getByText("Mesh details cannot be shown yet"), `${name}: mesh settings were never saved, so no mesh data can be shown`).toBeHidden();
  }
  j.done();
});

test("Load cluster: empty cluster ID is blocked", async ({ page }) => {
  const j = await open(page);
  await j.field("Cluster ID").fill("");
  await j.expectBlocked("Load cluster", j.button("Load cluster"), { "Cluster ID": j.field("Cluster ID") });
  j.done();
});

test("Mesh settings: empty and bad values are blocked", async ({ page }) => {
  const j = await open(page);
  await j.tab("Settings");
  const names = ["Request timeout (seconds)", "Maximum items per list", "Default telemetry window (seconds)", "Maximum telemetry window (seconds)", "Time window choices (minutes, comma separated)"];
  await j.expectBlocked("Mesh settings (empty)", j.button("Save settings"), Object.fromEntries(names.map((n) => [n, j.field(n)])));
  for (const n of names) await j.expectInlineError("Mesh settings", j.field(n), n, "-1");
  j.done();
});
