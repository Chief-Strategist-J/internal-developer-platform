import { expect, type Page } from "@playwright/test";

function required(name: string): string {
  const value = process.env[name];
  if (!value) throw new Error(`${name} is not set; load .env.keycloak.local before running the tests`);
  return value;
}

/** Signs in through the real identity provider and waits until the portal shell is shown. */
export async function signIn(page: Page): Promise<void> {
  const email = required("IDP_SEED_ADMIN_EMAIL");
  const password = required("IDP_SEED_ADMIN_PASSWORD");
  await page.goto("/");
  const start = page.getByRole("button", { name: "Sign in" }).or(page.getByRole("link", { name: "Sign in" })).first();
  await start.click();
  await page.locator("#username").fill(email);
  await page.locator("#password").fill(password);
  await page.locator("#kc-login").click();
  await expect(page.getByRole("button", { name: "Sign out" }).or(page.getByRole("link", { name: "Sign out" })).first()).toBeVisible({ timeout: 90_000 });
}
