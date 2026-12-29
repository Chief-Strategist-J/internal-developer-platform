import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "source-control-integration", "Source control");

test("every tab loads and connections and repositories match the API", async ({ page }) => {
  const j = await open(page);
  await j.api("/api/v1/source-control/connections");
  await j.api("/api/v1/source-control/repositories");
  for (const name of [/^Overview/, /^Repositories/, /^Commits/, /^CI\/CD/, /^Local Git/, /^Webhooks/]) {
    await j.tab(name);
    await page.waitForLoadState("networkidle");
  }
  await j.button("Refresh DLQ").click();
  j.done();
});

test("commit history shows the real commits and compares two refs", async ({ page }) => {
  const j = await open(page);
  await j.tab(/^Commits/);
  const rows = j.main.getByRole("button", { name: /^[0-9a-f]{8}/ });
  await expect(rows.first()).toBeVisible();
  const head = (await rows.first().innerText()).slice(0, 8);
  const base = (await rows.nth(1).innerText()).slice(0, 8);
  await j.field("Base Git Reference").fill(base);
  await j.field("Head Git Reference").fill(head);
  await j.button("Compare").click();
  await page.waitForLoadState("networkidle");
  await expect(j.main.getByText(head).first()).toBeVisible();
  j.done();
});

test("Register connection: empty and bad input is blocked", async ({ page }) => {
  const j = await open(page);
  await j.tab(/^Overview/);
  await j.field("Name").fill("");
  await j.field("Host address").fill("");
  const fields = { Name: j.field("Name"), "Host address": j.field("Host address"), "Credential (stored secret)": j.field("Credential (stored secret)") };
  await j.expectBlocked("Register connection (empty)", j.button("Verify and connect"), fields);
  await j.field("Host address").fill("not a host");
  await j.expectBlocked("Register connection (bad host)", j.button("Verify and connect"), { "Host address": j.field("Host address") });
  j.done();
});

test("Compare and workflow dispatch: empty input is blocked", async ({ page }) => {
  const j = await open(page);
  await j.tab(/^Commits/);
  await j.field("Base Git Reference").fill("");
  await j.field("Head Git Reference").fill("");
  await j.expectBlocked("Compare", j.button("Compare"), { "Base Git Reference": j.field("Base Git Reference"), "Head Git Reference": j.field("Head Git Reference") });
  await j.tab(/^CI\/CD/);
  await j.field("Ref").fill("");
  await j.expectBlocked("Dispatch workflow", j.button("Dispatch workflow"), { Workflow: j.field("Workflow"), Ref: j.field("Ref") });
  j.done();
});

test.fixme("connect a provider, dispatch and rerun workflows, clone: needs a test-owned Git host credential and repository; the only ones are the user's real GitHub account", () => {});
