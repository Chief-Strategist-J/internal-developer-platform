import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "cluster-overview", "Clusters & Docker");

test("every tab loads and namespaces match the API", async ({ page }) => {
  const j = await open(page);
  for (const name of ["Applications", "Cluster", "Workloads & events", "Network", "Volumes", "Where is my app", "Manage clusters"]) {
    await j.tab(name);
    await expect(j.main.getByRole("tabpanel").last()).toBeVisible();
    await page.waitForLoadState("networkidle");
  }
  expect(JSON.stringify(await j.api("/api/v1/cluster/namespaces?limit=200"))).toContain("dev");
  j.done();
});

test("create a service from the Network tab and see it", async ({ page }) => {
  const j = await open(page);
  const name = unique("e2e-svc");
  await j.tab("Network");
  await j.button("Create service").click();
  const d = j.dialog();
  await j.field("Namespace", d).fill("dev");
  await page.keyboard.press("Tab");
  await j.field("Name", d).fill(name);
  await j.field("Selector (key=value, one per line)", d).fill(`app=${name}`);
  await j.field("Ports (port[:targetPort[/protocol]], one per line)", d).fill("80:8080/TCP");
  await j.submit(j.button("Check (dry run)", d), /service/);
  await j.submit(j.button("Create", d), /service/);
  await expect(j.main.getByText(name).first()).toBeVisible();
  j.done();
});

for (const [button, tab, fields] of [
  ["Create service", "Network", ["Namespace", "Name"]],
  ["Create volume claim", "Volumes", ["Namespace", "Name", "Storage class", "Access mode", "Size"]]
] as const) {
  test(`${button}: empty form is blocked and fields are marked`, async ({ page }) => {
    const j = await open(page);
    await j.tab(tab);
    await j.button(button).click();
    const d = j.dialog();
    await j.expectBlocked(button, j.button("Create", d), Object.fromEntries(fields.map((f) => [f, j.field(f, d)])));
    j.done();
  });

  test(`${button}: a bad name is blocked`, async ({ page }) => {
    const j = await open(page);
    await j.tab(tab);
    await j.button(button).click();
    const d = j.dialog();
    await j.field("Namespace", d).fill("dev");
    await page.keyboard.press("Tab");
    await j.field("Name", d).fill("Not A Valid Name!");
    await j.expectBlocked(button, j.button("Create", d), { Name: j.field("Name", d) });
    j.done();
  });
}

test("Register cluster: empty and bad input is blocked", async ({ page }) => {
  const j = await open(page);
  await j.tab("Manage clusters");
  await j.button("Register cluster").click();
  const d = j.dialog();
  const fields = Object.fromEntries(["Cluster id", "Project id", "Encryption key name"].map((f) => [f, j.field(f, d)]));
  await j.expectBlocked("Register cluster (empty)", j.button("Save", d), fields);
  for (const input of Object.values(fields)) await input.fill("!! bad !!");
  await j.expectBlocked("Register cluster (bad values)", j.button("Save", d), fields);
  j.done();
});

test("Where is my app: empty search is blocked", async ({ page }) => {
  const j = await open(page);
  await j.tab("Where is my app");
  await j.expectBlocked("Where is my app", j.button("Find"), { "Deploy run id": j.field("Deploy run id"), Service: j.field("Service") });
  j.done();
});
