/**
 * Shared harness for the per-feature specs: real sign-in, real backend, no interception.
 * Each test fails on page errors and on any /api response >= 400. /telemetry is asserted
 * only in centralized-observability.spec.ts.
 */
import fs from "node:fs";
import { expect, test, type Locator, type Page } from "@playwright/test";
import { signIn } from "./sign_in";

const BROWSER = "/usr/bin/brave-browser";
if (fs.existsSync(BROWSER)) test.use({ launchOptions: { executablePath: BROWSER } });

/** 404 is how the backend says "no GCP connection saved yet"; the shell asks on every load. */
const EXPECTED = [/^GET 404 \/api\/v1\/clusters\/gcp-connection$/];
const MUTATING = /^(POST|PUT|PATCH|DELETE)$/;

export const stamp = (): string => `e2e-${Date.now().toString(36)}`;

export interface Portal {
  page: Page;
  /** "METHOD status path" of every /api response in the current test. */
  calls: string[];
  /** method + path of every mutating /api request, in order. */
  sent: string[];
  /** Failures the current test expects, matched against "METHOD status path". */
  allow: RegExp[];
  open(id: string, title?: string): Promise<void>;
  tab(name: string | RegExp): Promise<void>;
  api<T = unknown>(path: string): Promise<T>;
  form(button: string): Locator;
  field(scope: Locator | Page, label: string): Locator;
  /** Submits with every required field emptied (or given a bad value) and asserts the UI blocks it. */
  rejects(button: string, bad?: Record<string, string>): Promise<void>;
  submit(button: string, path: RegExp): Promise<{ status: number; body: any }>;
  confirmIfAsked(): Promise<void>;
}

export function usePortal(): Portal {
  let auth: Record<string, string> = {};
  let problems: string[] = [];
  const portal = { calls: [], sent: [], allow: [] } as unknown as Portal;

  test.beforeAll(async ({ browser }, info) => {
    const size = { width: 1440, height: 900 };
    // E2E_VIDEO=<folder> keeps one video per feature, named after its spec file.
    const folder = process.env["E2E_VIDEO"];
    const page = await browser.newPage({ baseURL: info.project.use.baseURL, viewport: size, ...(folder ? { recordVideo: { dir: `${folder}/${info.file.split("/").pop()?.replace(".spec.ts", "")}`, size } } : {}) });
    portal.page = page;
    page.on("pageerror", (error) => problems.push(`pageerror: ${error.message.slice(0, 200)}`));
    page.on("request", (request) => {
      const { pathname } = new URL(request.url());
      if (!pathname.startsWith("/api/")) return;
      const headers = request.headers();
      if (headers["authorization"]) {
        auth = { authorization: headers["authorization"], ...(headers["x-tenant-id"] ? { "x-tenant-id": headers["x-tenant-id"] } : {}) };
      }
      if (MUTATING.test(request.method())) portal.sent.push(`${request.method()} ${pathname}`);
    });
    page.on("response", (response) => {
      const { pathname } = new URL(response.url());
      if (!pathname.startsWith("/api/")) return;
      const line = `${response.request().method()} ${response.status()} ${pathname}`;
      portal.calls.push(line);
      if (response.status() >= 400 && ![...EXPECTED, ...portal.allow].some((rule) => rule.test(line))) problems.push(line);
    });
    await signIn(page);
  });

  test.beforeEach(() => {
    problems = [];
    portal.calls.length = 0;
    portal.sent.length = 0;
    portal.allow.length = 0;
  });

  test.afterEach(async ({}, info) => {
    info.annotations.push({ type: "api-calls", description: [...new Set(portal.calls)].join("; ") });
    console.log(`  API [${info.title}]: ${[...new Set(portal.calls)].join("; ") || "none"}`);
    expect.soft(problems, "page errors and unexpected 4xx/5xx").toEqual([]);
  });

  test.afterAll(async () => portal.page?.close());

  portal.open = async (id, title) => {
    await portal.page.goto(`/#${id}`);
    await portal.page.reload();
    if (title) await expect(portal.page.locator("main").getByRole("heading", { name: title, level: 1 })).toBeVisible();
    await portal.page.waitForLoadState("networkidle");
  };
  portal.tab = async (name) => {
    const tab = portal.page.locator("main").getByRole("tab", { name }).first();
    await tab.click();
    await expect(tab).toHaveAttribute("aria-selected", "true");
    await portal.page.waitForLoadState("networkidle");
  };
  portal.api = async <T,>(path: string) => {
    const response = await portal.page.request.get(path, { headers: auth });
    expect(response.status(), `GET ${path}`).toBe(200);
    return (await response.json()) as T;
  };
  portal.form = (button) =>
    portal.page.locator("form").filter({ has: portal.page.getByRole("button", { name: button, exact: true }) }).first();
  portal.field = (scope, label) => scope.getByRole("textbox", { name: label }).first();

  portal.rejects = async (button, bad) => {
    const form = portal.form(button);
    await expect(form).toBeVisible();
    const inputs = form.locator("input:not([type=hidden]):not([type=checkbox]):not([readonly]), textarea");
    const targets: { label: string; input: Locator }[] = [];
    if (bad) {
      for (const [label, value] of Object.entries(bad)) {
        const input = portal.field(form, label);
        await input.fill(value);
        await input.blur();
        targets.push({ label, input });
      }
    } else {
      for (const input of await inputs.all()) {
        if (!(await input.isVisible()) || !(await input.isEditable())) continue;
        const required = await input.evaluate((el) => (el as HTMLInputElement).required || el.getAttribute("aria-required") === "true");
        if (!required) continue;
        await input.fill("");
        await input.blur();
        // A field with only one possible answer fills itself again, so it is not an empty field.
        if ((await input.inputValue()) !== "") continue;
        const label = await input.evaluate((el) => (el as HTMLInputElement).labels?.[0]?.innerText ?? el.getAttribute("aria-label") ?? "?");
        targets.push({ label: label.replace(/\s*\*\s*$/, "").trim(), input });
      }
      expect(targets.length, `"${button}" form marks no field as required`).toBeGreaterThan(0);
    }
    const before = portal.sent.length;
    const submit = form.getByRole("button", { name: button, exact: true });
    if (await submit.isEnabled()) await submit.click();
    await portal.page.waitForTimeout(1500);
    expect.soft(portal.sent.slice(before), `"${button}" must block ${bad ? "bad values " + JSON.stringify(bad) : "an empty submit"} in the browser`).toEqual([]);
    for (const { label, input } of targets) {
      const flagged = await input.evaluate((el) => {
        const field = el as HTMLInputElement;
        return el.getAttribute("aria-invalid") === "true" || (!!field.form && !field.form.noValidate && !field.validity.valid);
      });
      expect.soft(flagged, `"${button}" form: field "${label}" is not shown as wrong`).toBe(true);
    }
  };

  portal.submit = async (button, path) => {
    const [response] = await Promise.all([
      portal.page.waitForResponse((r) => r.request().method() !== "GET" && path.test(new URL(r.url()).pathname), { timeout: 30_000 }),
      portal.page.getByRole("button", { name: button, exact: true }).first().click()
    ]);
    const body = await response.json().catch(() => null);
    expect(response.status(), `${button}: ${body?.detail ?? body?.title ?? ""}`).toBeLessThan(300);
    return { status: response.status(), body };
  };

  portal.confirmIfAsked = async () => {
    const dialog = portal.page.getByRole("dialog");
    if (await dialog.isVisible({ timeout: 2000 }).catch(() => false)) {
      await dialog.getByRole("button", { name: /^(Confirm|Yes|Revoke|Delete|Remove|Disable|Retire|Restore)/ }).last().click();
    }
  };
  return portal;
}

/** The tests every feature screen shares: each tab opens, and the guided form refuses an empty submit. */
export function screenBasics(portal: Portal, id: string, title: string): void {
  test(`${title}: screen and every tab open`, async () => {
    await portal.open(id, title);
    const tabs = await portal.page.locator("main").getByRole("tablist").first().getByRole("tab").allInnerTexts();
    expect(tabs.length).toBeGreaterThan(0);
    for (const name of tabs) {
      await portal.tab(name.trim());
      await expect(portal.page.locator("main").getByRole("tabpanel").first()).not.toBeEmpty();
    }
  });

  test(`${title}: guided "Create & Run" form refuses an empty submit`, async () => {
    await portal.open(id, title);
    await portal.tab("Create & Run");
    const submit = portal.page.locator("main").getByRole("button", { name: "Submit", exact: true });
    test.skip(!(await submit.isVisible()), "This screen has no guided create form.");
    await portal.rejects("Submit");
  });
}
