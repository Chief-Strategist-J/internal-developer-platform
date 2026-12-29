import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = async (page: Page) => {
  const j = await FeatureJourney.open(page, "routing", "Routing");
  await j.button("Load cluster").click();
  await page.waitForLoadState("networkidle");
  return j;
};
const KINDS = ["Gateways", "Virtual services", "Destination rules", "Service entries", "Egress gateways"];

test("every tab loads for the cluster", async ({ page }) => {
  const j = await open(page);
  for (const name of [...KINDS, "Traffic policy", "Network changes", "Delivery settings"]) {
    await j.tab(name);
    await page.waitForLoadState("networkidle");
  }
  j.done();
});

for (const kind of KINDS) {
  test(`${kind}: empty create form is blocked and required fields are marked`, async ({ page }) => {
    const j = await open(page);
    await j.tab(kind);
    await j.button("Create").click();
    const scope = (await page.getByRole("dialog").count()) ? j.dialog() : j.main.getByRole("tabpanel").last();
    const required = scope.locator("input[required], textarea[required], input[aria-required='true']");
    await expect(required.first(), `${kind}: the form has no required field`).toBeVisible();
    const fields = Object.fromEntries((await required.all()).map((input, i) => [`required field ${i + 1}`, input]));
    await j.expectBlocked(kind, scope.getByRole("button", { name: /^(Create|Save|Submit|Propose)/ }).last(), fields);
    j.done();
  });
}

test("Traffic policy: loading without an application is blocked", async ({ page }) => {
  const j = await open(page);
  await j.tab("Traffic policy");
  await j.expectBlocked("Traffic policy", j.button("Load policy"), { "Application ID": j.field("Application ID"), Environment: j.field("Environment") });
  j.done();
});

test("delivery settings are configured so changes can be published", async ({ page }) => {
  const j = await open(page);
  await j.tab("Delivery settings");
  await expect(j.button("Edit delivery settings"), "delivery settings cannot be edited, so no network change can be published").toBeEnabled();
  j.done();
});

test.fixme("publish a route through GitOps and verify it in the cluster: needs saved delivery settings and a test-owned Git repository; saving platform settings would change existing records", () => {});
