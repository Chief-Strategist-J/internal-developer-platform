import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "identity-integration", "Identity");

const open = () => portal.open("identity-integration", "Identity");

test("identity: each directory sub-tab opens", async () => {
  await open();
  for (const name of [/Repository approvals/, /SCIM & WIF/, /Audit/, /Issuers & Mappings/]) await portal.tab(name);
});

test("identity: register an issuer and see it in UI and API", async () => {
  await open();
  const id = stamp();
  const url = `https://${id}.example.test`;
  const form = portal.form("Register issuer");
  await portal.field(form, "Issuer URL").fill(url);
  await portal.field(form, "Client ID").fill(id);
  await portal.submit("Register issuer", /^\/api\/v1\/identity\//);
  await expect(portal.page.getByRole("cell", { name: url }).first()).toBeVisible();
  expect(JSON.stringify(await portal.api("/api/v1/identity/issuers"))).toContain(url);
});

test("identity: create a group mapping and see it in UI and API", async () => {
  await open();
  const id = stamp();
  await portal.field(portal.form("Create mapping"), "Group ID").fill(id);
  await portal.submit("Create mapping", /^\/api\/v1\/identity\//);
  await expect(portal.page.getByRole("cell", { name: id }).first()).toBeVisible();
  expect(JSON.stringify(await portal.api("/api/v1/identity/group-mappings"))).toContain(id);
});

for (const button of ["Register issuer", "Create mapping"]) {
  test(`identity: "${button}" refuses empty`, async () => { await open(); await portal.rejects(button); });
}
test("identity: issuer form refuses a value that is not a URL", async () => {
  await open();
  await portal.field(portal.form("Register issuer"), "Client ID").fill(stamp());
  await portal.rejects("Register issuer", { "Issuer URL": "e2e not a url" });
});
test.fixme("identity: Trigger reconciliation, SCIM users, sessions", () => {
  // Not exercised: they act on every user of the tenant.
});
