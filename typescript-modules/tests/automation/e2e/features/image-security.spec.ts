import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "image-security", "Image security");

const open = () => portal.open("image-security", "Image security");
const digest = () => "sha256:" + Array.from(crypto.getRandomValues(new Uint8Array(32)), (b) => b.toString(16).padStart(2, "0")).join("");

test("image: assess an image returns an admission verdict", async () => {
  await open();
  const form = portal.form("Assess image");
  await portal.field(form, "Image repository").fill("docker.io/library/nginx");
  await portal.field(form, "Image digest").fill(digest());
  await portal.field(form, "Namespace").fill("dev");
  await portal.submit("Assess image", /^\/api\/v1\/image-security\//);
});

test("image: record a runtime digest and find it by digest", async () => {
  await open();
  const name = stamp();
  const value = digest();
  const form = portal.form("Record entry");
  await portal.field(form, "Workload name").fill(name);
  await portal.field(form, "Namespace").fill("dev");
  await portal.field(form, "Image digest").fill(value);
  await portal.submit("Record entry", /^\/api\/v1\/image-security\//);
  await portal.field(portal.page, "Filter by digest").fill(value);
  await portal.page.getByRole("button", { name: "Search digest" }).click();
  await expect(portal.page.getByRole("cell", { name }).first()).toBeVisible();
  expect(JSON.stringify(await portal.api("/api/v1/image-security/inventory"))).toContain(name);
});

for (const button of ["Assess image", "Record entry", "Create waiver"]) {
  test(`image: "${button}" refuses empty`, async () => { await open(); await portal.rejects(button); });
}
test("image: assess refuses a malformed digest", async () => {
  await open();
  const form = portal.form("Assess image");
  await portal.field(form, "Image repository").fill("docker.io/library/nginx");
  await portal.field(form, "Namespace").fill("dev");
  await portal.rejects("Assess image", { "Image digest": "not-a-digest" });
});
test.fixme("image: create waiver and Trigger stale rescan", () => {
  // Not exercised: a waiver is a standing security exception with a named approver and the screen offers no way to remove it;
  // the rescan acts on every recorded image, not only this test's.
});
