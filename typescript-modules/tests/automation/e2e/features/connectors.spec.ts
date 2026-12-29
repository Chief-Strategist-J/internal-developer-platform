import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "connectors", "Connectors");

test("connections, hosts and approvals load and match the API", async ({ page }) => {
  const j = await open(page);
  await page.waitForLoadState("networkidle");
  await j.api("/api/v1/cloud-connections");
  await j.api("/api/v1/cloud-connector-hosts");
  await j.api("/api/v1/cloud-connection-approvals");
  j.done();
});

test("Add AWS connection: empty and bad input is blocked", async ({ page }) => {
  const j = await open(page);
  await j.button("Add a connection").click();
  const names = ["Name", "Account ID (12 digits)", "Role ARN", "Default region", "Allowed regions"];
  const fields = Object.fromEntries(names.map((n) => [n, j.field(n, page.locator("body"))]));
  await j.expectBlocked("Add a connection (empty)", j.button("Add connection", page.locator("body")), fields);
  await fields["Account ID (12 digits)"]!.fill("abc");
  await fields["Role ARN"]!.fill("not-an-arn");
  await j.expectBlocked("Add a connection (bad values)", j.button("Add connection", page.locator("body")), { "Account ID (12 digits)": fields["Account ID (12 digits)"]!, "Role ARN": fields["Role ARN"]! });
  j.done();
});

test("Allowed hosts: empty and bad host is blocked", async ({ page }) => {
  const j = await open(page);
  const host = j.field("Host");
  await j.expectBlocked("Allow host (empty)", j.button("Allow host"), { Host: host });
  await host.fill("not a host !!");
  await j.expectBlocked("Allow host (bad value)", j.button("Allow host"), { Host: host });
  j.done();
});

test.fixme("add a cloud connection and verify it: AWS/GCP/Azure sign-in is unavailable on a local cluster, and the HTTP token type needs a test-owned token and allowed host that cannot be removed safely", () => {});
