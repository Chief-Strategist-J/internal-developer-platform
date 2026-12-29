import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "kubernetes-workload-provisioning", "Workloads");

test("workloads and timeline load and match the API", async ({ page }) => {
  const j = await open(page);
  await page.waitForLoadState("networkidle");
  await j.api("/api/v1/workloads");
  await j.api("/api/v1/workloads/timeline");
  j.done();
});

test("provision a workload, fetch it and record an incident event", async ({ page }) => {
  const image = process.env["TEST_WORKLOAD_IMAGE"];
  test.fixme(!image, "TEST_WORKLOAD_IMAGE (digest-pinned image the cluster can pull) is not set");
  const j = await open(page);
  const name = unique("e2e-wl");
  await j.field("Namespace").fill("dev");
  await page.keyboard.press("Tab");
  await j.field("Workload name").fill(name);
  await page.keyboard.press("Tab");
  await j.field("Container image").fill(image!);
  await page.keyboard.press("Tab");
  await j.submit(j.button("Provision workload"), /workloads$/);
  expect(JSON.stringify(await j.api("/api/v1/workloads"))).toContain(name);
  await j.pick(j.field("Workload"), new RegExp(name));
  await j.button("Fetch").click();
  await expect(j.main.getByText(name).first()).toBeVisible();
  await j.pick(j.field("Workload", j.main, 1), new RegExp(name));
  await j.field("Description").fill(`${name} deployed by test`);
  await j.submit(j.button("Record"), /timeline/);
  await expect(j.main.getByText(`${name} deployed by test`).first()).toBeVisible();
  j.done();
});

test("Provision workload: empty and bad input is blocked", async ({ page }) => {
  const j = await open(page);
  const names = ["Namespace", "Workload name", "Container image"];
  await j.expectBlocked("Provision workload (empty)", j.button("Provision workload"), Object.fromEntries(names.map((n) => [n, j.field(n)])));
  await j.field("Namespace").fill("dev");
  await j.field("Workload name").fill("Bad Name !!");
  await j.field("Container image").fill("nginx:latest");
  await j.field("CPU request").fill("lots");
  await j.expectBlocked("Provision workload (bad values)", j.button("Provision workload"), { "Workload name": j.field("Workload name"), "Container image": j.field("Container image"), "CPU request": j.field("CPU request") });
  j.done();
});

test("Fetch and Record: empty form is blocked", async ({ page }) => {
  const j = await open(page);
  await j.expectBlocked("Inspect workload by ID", j.button("Fetch"), { Workload: j.field("Workload") });
  await j.expectBlocked("Record timeline event", j.button("Record"), { Workload: j.field("Workload", j.main, 1), Description: j.field("Description") });
  j.done();
});
