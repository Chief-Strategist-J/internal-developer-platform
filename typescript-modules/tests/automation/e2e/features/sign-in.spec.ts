import { expect, test, type Page } from "@playwright/test";
import fs from "node:fs";
import { signIn } from "../support/sign_in";

if (fs.existsSync("/usr/bin/brave-browser")) test.use({ launchOptions: { executablePath: "/usr/bin/brave-browser" } });

const signInControl = (page: Page) => page.getByRole("button", { name: "Sign in" }).or(page.getByRole("link", { name: "Sign in" })).first();
const signOutControl = (page: Page) => page.getByRole("button", { name: "Sign out" }).or(page.getByRole("link", { name: "Sign out" })).first();

test("sign-in then sign-out ends the session", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await signIn(page);
  await signOutControl(page).click();
  await expect(signInControl(page)).toBeVisible();
  await page.reload();
  await expect(signInControl(page)).toBeVisible();
  expect((await page.request.get("/api/v1/auth/me")).status()).toBe(401);
  expect(errors).toEqual([]);
});

test("protected API refuses a visitor who is not signed in", async ({ page }) => {
  expect((await page.request.get("/api/v1/services")).status()).toBe(401);
});

test("identity provider refuses empty and wrong credentials", async ({ page }) => {
  await page.goto("/");
  await signInControl(page).click();
  await page.locator("#kc-login").click();
  await expect(page.locator("#username")).toHaveAttribute("aria-invalid", "true");
  await page.locator("#username").fill(`${Date.now()}@example.test`);
  await page.locator("#password").fill("not-the-password");
  await page.locator("#kc-login").click();
  await expect(page.getByText(/Invalid (username|email)/i)).toBeVisible();
});
