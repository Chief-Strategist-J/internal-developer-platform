/** Deploy forms, read-only: nothing here submits a deploy. The deploy itself is covered by `scripts/run/dev.sh e2e`. */
import { expect, test, type Page } from "@playwright/test";
import { FeatureJourney } from "../page-objects/portal/feature_journey_page";

test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" }, actionTimeout: 45_000 });

const open = (page: Page) => FeatureJourney.open(page, "deployment-orchestrator", "Deployments");
const press = (j: FeatureJourney, name: string) =>
  j.main.getByRole("tab", { name: new RegExp(`^${name}`) }).or(j.main.getByRole("button", { name: new RegExp(`^${name}`) })).or(j.main.getByText(name, { exact: true })).first().click();

async function openBuildForm(j: FeatureJourney): Promise<void> {
  for (const name of ["Manual deploy", "Build from your code", "Build and deploy"]) await press(j, name);
}

test("Build and deploy: the Repository list offers every registered repository", async ({ page }) => {
  const j = await open(page);
  await openBuildForm(j);
  const { data } = await j.api<{ data: { owner: string; name: string }[] }>("/api/v1/source-control/repositories");
  expect(data.length, "no repository is registered under Source control").toBeGreaterThan(0);
  await j.field("Repository").click();
  for (const repo of data) await expect(page.getByRole("option", { name: `${repo.owner}/${repo.name}` })).toBeVisible();
  j.done();
});

test("Build and deploy: with nothing chosen, the next step cannot be reached", async ({ page }) => {
  const j = await open(page);
  await openBuildForm(j);
  await expect(j.field("Branch")).toBeDisabled();
  await expect(j.field("Commit")).toBeDisabled();
  await expect(j.button("Next step")).toBeDisabled();
  j.done();
});

test("Build and deploy: text that matches no repository selects nothing", async ({ page }) => {
  const j = await open(page);
  await openBuildForm(j);
  const repository = j.field("Repository");
  await repository.click();
  await repository.pressSequentially("   no-such-repository-!!!   ");
  await repository.blur();
  await expect(j.button("Next step")).toBeDisabled();
  await expect(j.field("Branch")).toBeDisabled();
  j.done();
});

test("Build and deploy: a reload in the middle of the form starts it empty", async ({ page }) => {
  const j = await open(page);
  await openBuildForm(j);
  await j.pick(j.field("Repository"));
  await expect(j.field("Branch")).toBeEnabled();
  await page.reload();
  await openBuildForm(j);
  await expect(j.button("Next step")).toBeDisabled();
  j.done();
});
