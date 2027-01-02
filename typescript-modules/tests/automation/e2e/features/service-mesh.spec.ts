import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney } from "../page-objects/portal/feature_journey_page";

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

test("Mesh settings: a default window above the maximum is refused and nothing is saved", async ({ page }) => {
  const j = await open(page);
  await j.tab("Settings");
  const before = await j.api<{ data: unknown }>("/api/v1/mesh/settings");
  const values = { "Request timeout (seconds)": "10", "Maximum items per list": "10", "Default telemetry window (seconds)": "100", "Maximum telemetry window (seconds)": "10", "Time window choices (minutes, comma separated)": "5" };
  for (const [label, value] of Object.entries(values)) await j.field(label).fill(value);
  await j.button("Save settings").click();
  await expect(j.main.getByText("defaultWindowSeconds must be at most maxWindowSeconds").first()).toBeVisible();
  expect((await j.api<{ data: unknown }>("/api/v1/mesh/settings")).data).toEqual(before.data);
  expect(j.problems.filter((p) => p !== "PUT /api/v1/mesh/settings 422" && !/\/mesh\/(services|status|namespaces) 409$/.test(p)), "page errors and unexpected 4xx/5xx").toEqual([]);
});
