/** Real-browser journey driver for one portal section: navigation, fields, API reads and strict failure capture. */
import { expect, type Locator, type Page } from "@playwright/test";
import { signIn } from "../../support/sign_in";

const SETTLE_MS = Number(process.env["TEST_SETTLE_MS"] ?? "1500");
// Reads that answer 404 to mean "not configured yet"; every other 4xx/5xx fails the test.
const NOT_CONFIGURED = [/\/clusters\/gcp-connection$/, /\/local\/status$/];
const WRITE = new Set(["POST", "PUT", "PATCH", "DELETE"]);
const BENIGN_POST = [/\/telemetry\//, /\/dev-login$/, /\/auth\//];

export class FeatureJourney {
  public readonly problems: string[] = [];
  public readonly calls: string[] = [];
  private readonly writes: string[] = [];
  public readonly main: Locator;

  private constructor(public readonly page: Page) {
    this.main = page.locator("main");
    page.on("pageerror", (e) => this.problems.push(`page error: ${e.message}`));
    page.on("request", (r) => {
      const path = new URL(r.url()).pathname;
      if (WRITE.has(r.method()) && !BENIGN_POST.some((p) => p.test(path))) this.writes.push(`${r.method()} ${path}`);
    });
    page.on("response", (r) => {
      const path = new URL(r.url()).pathname;
      if (!path.startsWith("/api/")) return;
      const line = `${r.request().method()} ${path} ${r.status()}`;
      this.calls.push(line);
      const sent = this.writes.indexOf(`${r.request().method()} ${path}`);
      if (sent >= 0) this.writes[sent] = line;
      if (r.status() >= 400 && !(r.status() === 404 && NOT_CONFIGURED.some((p) => p.test(path)))) this.problems.push(line);
    });
  }

  public static async open(page: Page, id: string, heading: string): Promise<FeatureJourney> {
    const journey = new FeatureJourney(page);
    await signIn(page);
    await page.evaluate((hash) => { window.location.hash = hash; }, id);
    await expect(journey.main.getByRole("heading", { name: heading, exact: true }).first()).toBeVisible();
    return journey;
  }

  public dialog(): Locator {
    return this.page.getByRole("dialog").last();
  }

  public async tab(name: string | RegExp): Promise<void> {
    await this.main.getByRole("tab", { name }).first().click();
  }

  public button(name: string | RegExp, scope: Locator = this.main): Locator {
    return scope.getByRole("button", { name, exact: typeof name === "string" }).first();
  }

  public field(label: string, scope: Locator = this.main, nth = 0): Locator {
    const escaped = label.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    return scope.getByLabel(new RegExp(`^${escaped}(\\s*\\*)?$`)).nth(nth);
  }

  public async pick(input: Locator, option?: string | RegExp): Promise<string> {
    await input.click();
    const options = this.page.getByRole("option", option === undefined ? {} : { name: option });
    await expect(options.first(), "the list offers nothing to pick").toBeVisible();
    const chosen = (await options.first().innerText()).trim();
    await options.first().click();
    return chosen;
  }

  public async api<T = unknown>(path: string): Promise<T> {
    const token = await this.page.evaluate(() => (JSON.parse(window.localStorage.getItem("idp-session") ?? "{}") as { token?: string }).token ?? "");
    const claims = JSON.parse(Buffer.from(token.split(".")[1] ?? "", "base64url").toString()) as { tenantId?: string };
    const res = await this.page.request.get(path, { headers: { Authorization: `Bearer ${token}`, ...(claims.tenantId ? { "X-Tenant-ID": claims.tenantId } : {}) } });
    expect(res.status(), `GET ${path}`).toBeLessThan(400);
    return (await res.json()) as T;
  }

  /** Clicks and returns the status of the write it caused. */
  public async submit(button: Locator, path: RegExp): Promise<number> {
    await expect(button).toBeEnabled();
    const [res] = await Promise.all([
      this.page.waitForResponse((r) => WRITE.has(r.request().method()) && path.test(new URL(r.url()).pathname), { timeout: 60_000 }),
      button.click()
    ]);
    expect(res.status(), `${res.request().method()} ${new URL(res.url()).pathname}: ${res.ok() ? "" : await res.text()}`).toBeLessThan(400);
    return res.status();
  }

  private async marked(input: Locator): Promise<boolean> {
    return input.evaluate((el) => {
      const control = el as HTMLInputElement;
      return control.getAttribute("aria-invalid") === "true" || Boolean(control.form && control.validity && !control.validity.valid);
    });
  }

  /** The submit must send nothing, and each named field must be shown as wrong. */
  public async expectBlocked(form: string, button: Locator, fields: Record<string, Locator>): Promise<void> {
    const before = this.writes.length;
    const seen = this.problems.length;
    if (await button.isEnabled()) await button.click();
    await this.page.waitForTimeout(SETTLE_MS);
    expect.soft(this.writes.slice(before), `${form}: the UI sent a request instead of blocking the input`).toEqual([]);
    for (const [name, input] of Object.entries(fields)) {
      expect.soft(await this.marked(input), `${form}: field "${name}" is not shown as wrong`).toBe(true);
    }
    // The refusal is already reported above.
    this.problems.length = seen;
  }

  /** Settings forms overwrite live platform values, so bad input is checked inline and never saved. */
  public async expectInlineError(form: string, input: Locator, name: string, bad: string): Promise<void> {
    const held = await input.inputValue();
    await input.fill(bad);
    await input.blur();
    expect.soft(await this.marked(input), `${form}: field "${name}" accepts ${JSON.stringify(bad)} without showing an error`).toBe(true);
    await input.fill(held);
  }

  public done(): void {
    console.log(`API calls (${this.calls.length}): ${[...new Set(this.calls.map((c) => c.replace(/\/[a-z]+_[0-9a-f]{16,}/g, "/:id")))].join("; ")}`);
    expect(this.problems, "page errors and unexpected 4xx/5xx").toEqual([]);
  }
}

export const unique = (prefix: string): string => `${prefix}-${Date.now().toString(36)}`;
