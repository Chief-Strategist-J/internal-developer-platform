import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "policy-as-code", "Policies");

const open = () => portal.open("policy-as-code", "Policies");

test("policy: create through the form, see it listed in UI and API", async () => {
  await open();
  const id = stamp();
  const form = portal.form("Create policy");
  await portal.field(form, "External ID").fill(id);
  await portal.field(form, "Name").fill(id);
  await portal.field(form, "Detection pair").fill(`${id}-runtime`);
  await portal.submit("Create policy", /^\/api\/v1\/policies/);
  await expect(portal.page.getByRole("cell", { name: id }).first()).toBeVisible();
  expect(JSON.stringify(await portal.api("/api/v1/policies"))).toContain(id);
});

test("policy: admission evaluation returns a decision", async () => {
  await open();
  const form = portal.form("Evaluate admission");
  await portal.field(form, "Namespace").fill("dev");
  await portal.field(form, "Workload name").fill(stamp());
  await portal.submit("Evaluate admission", /^\/api\/v1\//);
});

test("policy: create form refuses empty", async () => { await open(); await portal.rejects("Create policy"); });
test("policy: evaluate form refuses empty", async () => { await open(); await portal.rejects("Evaluate admission"); });
test("policy: evaluate form refuses a manifest that is not JSON", async () => {
  await open();
  const form = portal.form("Evaluate admission");
  await portal.field(form, "Namespace").fill("dev");
  await portal.field(form, "Workload name").fill(stamp());
  await portal.rejects("Evaluate admission", { "Resource manifest JSON": "{bad" });
});
test.fixme("policy: Run audit scan / Reconcile exceptions / raise exception", () => {
  // Not exercised: they change the state of policies and exceptions this test did not create.
});
