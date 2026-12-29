import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "platform-regime", "Regulatory regime");

const open = () => portal.open("platform-regime", "Regulatory regime");

test("regime: active regime on screen matches the API", async () => {
  await open();
  const regime = await portal.api<any>("/api/v1/regimes/active");
  const data = regime.data ?? regime;
  await expect(portal.page.getByRole("cell", { name: data.jurisdiction, exact: true })).toBeVisible();
  await portal.page.getByRole("button", { name: "Refresh" }).click();
});
test("regime: register form refuses empty", async () => { await open(); await portal.rejects("Register regime"); });
test.fixme("regime: register and activate a regime", () => {
  // Not exercised: it replaces the tenant's active regime.
});
