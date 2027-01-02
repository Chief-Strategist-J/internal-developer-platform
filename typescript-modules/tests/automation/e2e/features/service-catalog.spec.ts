import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "service-catalog", "Service catalog");

const open = () => portal.open("service-catalog", "Service catalog");

test("catalog: register a service, filter it, confirm in API", async () => {
  await open();
  const id = stamp();
  const form = portal.form("Register");
  await portal.field(form, "Service ID").fill(id);
  await portal.field(form, "Display name").fill(`${id} name`);
  await portal.field(form, "Owner email").fill(`${id}@example.test`);
  await portal.submit("Register", /^\/api\/v1\/services/);
  await portal.field(portal.page, "Filter services").fill(id);
  await expect(portal.page.getByRole("cell", { name: id, exact: true }).first()).toBeVisible();
  expect(JSON.stringify(await portal.api("/api/v1/services"))).toContain(id);
});

for (const button of ["Register", "Save DNS settings", "Add domain"]) {
  test(`catalog: "${button}" refuses empty`, async () => { await open(); await portal.rejects(button); });
}
test("catalog: register refuses a bad owner email", async () => {
  await open();
  const form = portal.form("Register");
  await portal.field(form, "Service ID").fill(stamp());
  await portal.field(form, "Display name").fill(stamp());
  await portal.rejects("Register", { "Owner email": "not-an-email" });
});
test("catalog: register refuses values made only of spaces", async () => {
  await open();
  const form = portal.form("Register");
  await portal.field(form, "Service ID").fill("   ");
  await portal.field(form, "Display name").fill("   ");
  await portal.field(form, "Owner email").fill(`${stamp()}@example.test`);
  const before = portal.sent.length;
  await form.getByRole("button", { name: "Register", exact: true }).click();
  await expect(portal.field(form, "Owner email")).not.toHaveValue("");
  expect(portal.sent.slice(before)).toEqual([]);
});
test.fixme("catalog: save DNS settings and add a domain", () => {
  // Blocked: no DNS settings or cloud connection are configured, and saving test values would change tenant-wide settings.
});
