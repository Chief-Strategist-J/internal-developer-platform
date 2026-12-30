import { expect, test } from "@playwright/test";
import { stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();

test("master data: add a value, keep it over a reload, remove it", async () => {
  await portal.open("master-data", "Master data");
  const value = stamp();
  const input = portal.page.getByRole("textbox", { name: "Approver roles", exact: true });
  await input.fill(value);
  await input.press("Enter");
  await expect(portal.page.getByText(value, { exact: true })).toBeVisible();
  await portal.open("master-data", "Master data");
  await expect(portal.page.getByText(value, { exact: true })).toBeVisible();
  await input.click();
  await input.press("Backspace");
  await expect(portal.page.getByText(value, { exact: true })).toHaveCount(0);
});

test("master data: blank and duplicate values are not added", async () => {
  await portal.open("master-data", "Master data");
  const input = portal.page.getByRole("textbox", { name: "Approver roles", exact: true });
  const value = stamp();
  for (const entry of ["   ", value, value]) {
    await input.fill(entry);
    await input.press("Enter");
  }
  await expect(portal.page.getByText(value, { exact: true })).toHaveCount(1);
});

test("master data: settings tab and restore defaults", async () => {
  await portal.open("master-data", "Master data");
  await portal.tab(/Settings/);
  await portal.tab("Master lists");
  await portal.page.getByRole("button", { name: "Restore defaults" }).click();
  await portal.confirmIfAsked();
});
