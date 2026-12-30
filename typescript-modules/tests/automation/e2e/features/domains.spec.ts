import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "domains", "Domains and DNS");

test("domain list loads", async ({ page }) => {
  const j = await open(page);
  await j.button("Refresh").click();
  await page.waitForLoadState("networkidle");
  j.done();
});

test("add a domain", async ({ page }) => {
  const j = await open(page);
  await page.waitForLoadState("networkidle");
  await expect(j.main.getByText("No DNS settings yet"), "DNS settings were never saved and no DNS provider connection exists, so no domain can be added").toBeHidden();
  const host = `${unique("e2e")}.example.com`;
  await j.field("Hostname").fill(host);
  await j.pick(j.field("Environment"));
  await j.field("DNS zone").fill(host);
  await j.pick(j.field("Cloud connection"));
  await j.submit(j.button("Add domain"), /domains/);
  await expect(j.main.getByText(host).first()).toBeVisible();
  j.done();
});

test("Add domain: empty and bad input is blocked", async ({ page }) => {
  const j = await open(page);
  const names = ["Hostname", "Environment", "Target port", "DNS zone", "Cloud connection"];
  await j.field("Target port").fill("");
  await j.expectBlocked("Add a domain (empty)", j.button("Add domain"), Object.fromEntries(names.map((n) => [n, j.field(n)])));
  await j.field("Hostname").fill("not a hostname !!");
  await j.field("Target port").fill("99999");
  await j.expectBlocked("Add a domain (bad values)", j.button("Add domain"), { Hostname: j.field("Hostname"), "Target port": j.field("Target port") });
  j.done();
});

test("DNS settings: empty form is blocked and fields are marked", async ({ page }) => {
  const j = await open(page);
  const names = ["Provider requests per second", "Route 53 signing region", "Recheck after (seconds)", "Records per check"];
  await j.expectBlocked("DNS settings", j.button("Save DNS settings"), Object.fromEntries(names.map((n) => [n, j.field(n)])));
  j.done();
});
