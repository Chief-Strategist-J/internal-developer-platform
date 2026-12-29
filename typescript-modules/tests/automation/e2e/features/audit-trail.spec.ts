import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "platform-audit-trail", "Audit trail");

const open = () => portal.open("platform-audit-trail", "Audit trail");

test("audit: events load, filter narrows them, API agrees", async () => {
  await open();
  const rows = portal.page.locator("main table tbody tr");
  await expect(rows.first()).toBeVisible();
  const events = JSON.stringify(await portal.api("/api/v1/audit/events"));
  const first = (await rows.first().getByRole("cell").first().innerText()).trim();
  expect(events).toContain(first);
  const filter = portal.field(portal.page, "Filter events");
  await filter.fill(first);
  await expect(rows.first()).toContainText(first);
  await filter.fill(stamp());
  await expect(rows.filter({ hasText: first })).toHaveCount(0);
});

test("audit: tier selector, refresh and load more", async () => {
  await open();
  await portal.field(portal.page, "Tier").click();
  await portal.page.getByRole("option", { name: /Tier 1/ }).click();
  await expect(portal.page.locator("main table tbody tr").first()).toContainText("Tier 1");
  await portal.page.getByRole("button", { name: "Refresh" }).first().click();
  const more = portal.page.getByRole("button", { name: "Load more" });
  if (await more.isVisible()) await more.click();
  await portal.page.waitForLoadState("networkidle");
});
