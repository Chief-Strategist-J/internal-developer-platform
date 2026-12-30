import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "cost-allocation", "Cost allocation");

const open = () => portal.open("cost-allocation", "Cost allocation");

test("cost: run an allocation, then fetch and replay it", async () => {
  await open();
  const id = stamp();
  const form = portal.form("Run allocation");
  await portal.field(form, "Run ID").fill(id);
  await portal.field(form, "Platform cost center").fill("e2e-platform");
  await portal.field(form, "Invoice net minor").fill("0");
  await portal.field(form, "Billing lines JSON").fill("[]");
  await portal.submit("Run allocation", /^\/api\/v1\/cost-allocation\/runs/);
  await portal.field(portal.page, "Run ID").first().fill(id);
  await portal.page.getByRole("button", { name: "Fetch run" }).click();
  await expect(portal.page.getByRole("button", { name: "Replay" })).toBeEnabled();
  await portal.submit("Replay", /:replay$/);
  expect(JSON.stringify(await portal.api(`/api/v1/cost-allocation/runs/${id}`))).toContain(id);
});

test("cost: run form refuses empty", async () => { await open(); await portal.rejects("Run allocation"); });
test("cost: run form refuses a negative amount, bad month, bad currency and bad JSON", async () => {
  await open();
  const form = portal.form("Run allocation");
  await portal.field(form, "Platform cost center").fill("e2e-platform");
  await portal.rejects("Run allocation", {
    "Invoice month": "2026-99",
    "Invoice net minor": "-5",
    Currency: "DOLLARS",
    "Billing lines JSON": "{bad"
  });
});
test.fixme("cost: publish a statement", () => {
  // Not exercised: a published statement can never be changed or removed.
});
