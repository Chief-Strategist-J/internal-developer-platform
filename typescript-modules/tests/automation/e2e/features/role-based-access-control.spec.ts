import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "role-based-access-control", "Role-Based Access Control");

const open = () => portal.open("role-based-access-control", "Role-Based Access Control");

test("rbac: identity shown matches /auth/me and a permission check answers", async () => {
  await open();
  const me = await portal.api<any>("/api/v1/auth/me");
  const subject = (me.data ?? me).subjectId;
  expect(subject).toBeTruthy();
  await expect(portal.page.locator("main").getByText(subject).first()).toBeVisible();
  await portal.submit("Check", /^\/api\/v1\/auth\//);
});

for (const button of ["Validate role hierarchy", "Analyze least privilege"]) {
  test(`rbac: ${button}`, async () => { await open(); await portal.submit(button, /^\/api\/v1\/auth\//); });
}

test("rbac: temporary grant dialog refuses empty", async () => {
  await open();
  await portal.page.getByRole("button", { name: "Request temporary grant" }).click();
  const dialog = portal.page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  const button = (await dialog.locator("button[type=submit]").innerText()).trim();
  await portal.rejects(button);
});

test.fixme("rbac: request a temporary grant and revoke it; give a person a role; block an account", () => {
  // Not exercised: these change real access for real people; no second throwaway account is configured for tests.
});
