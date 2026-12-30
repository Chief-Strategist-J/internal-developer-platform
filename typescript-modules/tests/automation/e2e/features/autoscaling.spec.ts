import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney, unique } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "autoscaling", "Autoscaling");
const fill = async (j: FeatureJourney, namespace: string, workload: string) => {
  await j.field("Namespace").fill(namespace);
  await j.page.keyboard.press("Tab");
  await j.field("Workload name").fill(workload);
  await j.page.keyboard.press("Tab");
};

test("evaluate a scaling plan and see the verdict", async ({ page }) => {
  const j = await open(page);
  await fill(j, "dev", unique("e2e-scale"));
  const before = await j.main.innerText();
  await j.submit(j.button("Evaluate plan"), /autoscaling/);
  await expect.poll(() => j.main.innerText()).not.toBe(before);
  await expect(j.main.getByText(/pass|fail|allowed|rejected|violation|invariant/i).last()).toBeVisible();
  j.done();
});

test("Evaluate plan: empty and bad input is blocked", async ({ page }) => {
  const j = await open(page);
  await j.expectBlocked("Evaluate plan (empty)", j.button("Evaluate plan"), { Namespace: j.field("Namespace"), "Workload name": j.field("Workload name") });
  await fill(j, "dev", "e2e-scale-bad");
  await j.field("Minimum replicas").fill("10");
  await j.field("Maximum replicas").fill("2");
  await j.expectBlocked("Evaluate plan (min above max)", j.button("Evaluate plan"), { "Maximum replicas": j.field("Maximum replicas") });
  j.done();
});

test.fixme("apply a scaler to a workload and watch it scale: the page only evaluates a plan; the portal offers no apply or list action", () => {});
