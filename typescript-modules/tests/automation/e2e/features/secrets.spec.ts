import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "secrets-management", "Secrets");

const open = () => portal.open("secrets-management", "Secrets");

test("secrets: save, rotate and revoke an own secret; value never returned", async () => {
  await open();
  const name = `e2e/${stamp()}`;
  const value = stamp() + stamp();
  const form = portal.form("Save");
  await portal.field(form, "Name").fill(name);
  await portal.field(form, "Value").fill(value);
  await portal.submit("Save", /^\/api\/v1\/secrets/);
  const row = portal.page.getByRole("row").filter({ hasText: name });
  await expect(row).toContainText("Active");
  const listed = JSON.stringify(await portal.api("/api/v1/secrets"));
  expect(listed).toContain(name);
  expect(listed).not.toContain(value);

  await row.getByRole("button", { name: "New value" }).click();
  const dialog = portal.page.getByRole("dialog");
  const scope = (await dialog.isVisible({ timeout: 2000 }).catch(() => false)) ? dialog : portal.form("Save version");
  await scope.getByRole("textbox", { name: "Value" }).fill(stamp());
  await scope.locator("button[type=submit]").click();
  await expect(row.getByRole("cell").nth(1)).toHaveText("2");

  await row.getByRole("button", { name: "Revoke" }).click();
  await portal.confirmIfAsked();
  await expect(row).not.toContainText("Active");
});

for (const button of ["Save", "Set key"]) {
  test(`secrets: "${button}" refuses empty`, async () => { await open(); await portal.rejects(button); });
}
test.fixme("secrets: Set encryption key", () => {
  // Set once per team; a test value would permanently replace the real key address.
});
