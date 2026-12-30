import fs from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import { signIn } from "../support/sign_in";

/** Phase-driven journey over the real deploy chain: E2E_PHASE picks the screen, E2E_OUT receives the evidence. */
const PHASE = process.env["E2E_PHASE"] ?? "recon";
const OUT = process.env["E2E_OUT"] ?? "test-results/deploy-chain";
const HASH = process.env["E2E_HASH"] ?? "deployment-orchestrator";
const BROWSER = process.env["E2E_BROWSER_PATH"];
test.use(BROWSER ? { launchOptions: { executablePath: BROWSER, headless: true } } : {});

// E2E_VIDEO=1 records the whole run as a video in the test output folder.
if (process.env["E2E_VIDEO"]) test.use({ viewport: { width: 1440, height: 900 }, video: { mode: "on", size: { width: 1440, height: 900 } } });

const calls: { method: string; url: string; status: number; trace: string; body: string }[] = [];

async function record(page: Page, name: string): Promise<void> {
  await page.screenshot({ path: `${OUT}/${name}.png`, fullPage: true, timeout: 20_000 }).catch((e) => console.log("screenshot failed", String(e).slice(0, 80)));
  fs.writeFileSync(`${OUT}/${name}.txt`, await page.locator("body").innerText());
  fs.writeFileSync(`${OUT}/${name}.calls.json`, JSON.stringify(calls, null, 1));
}

test.beforeEach(async ({ page }) => {
  fs.mkdirSync(OUT, { recursive: true });
  page.on("response", async (res) => {
    const url = res.url();
    if (!url.includes(":8090") && !/\/(api\/)?v1\//.test(url)) return;
    const request = res.request();
    const body = request.method() !== "GET" || res.status() >= 400 || /build-options|deployments\/dep|rollback/.test(url) ? await res.text().catch(() => "") : "";
    calls.push({ method: request.method(), url, status: res.status(), trace: res.headers()["x-trace-id"] ?? res.headers()["traceparent"] ?? "", body: body.slice(0, 1500) });
  });
  await signIn(page);
  await page.evaluate((hash) => { window.location.hash = hash; }, HASH);
});

async function pick(page: Page, label: string | RegExp, option: RegExp): Promise<void> {
  await page.getByRole("textbox", { name: label }).or(page.getByRole("combobox", { name: label })).first().click();
  await page.getByRole("option", { name: option }).first().click();
  console.log(new Date().toISOString(), "picked", String(label));
}

type Reply = { status: number; body: any };

/** The platform's own API, called from the signed-in browser session, for steps no screen can drive. */
async function api(page: Page, method: string, path: string, body?: unknown, headers: Record<string, string> = {}): Promise<Reply> {
  const reply = await page.evaluate(async (r) => {
    const token = (JSON.parse(window.localStorage.getItem("idp-session") ?? "{}") as { token?: string }).token ?? "";
    const claims = JSON.parse(atob((token.split(".")[1] ?? "").replaceAll("-", "+").replaceAll("_", "/"))) as { tenantId: string };
    const res = await fetch(r.path.replace("{tenant}", claims.tenantId), {
      method: r.method,
      headers: { Authorization: `Bearer ${token}`, "X-Tenant-ID": claims.tenantId, "Content-Type": "application/json", ...(r.method === "GET" ? {} : { "Idempotency-Key": crypto.randomUUID() }), ...r.headers },
      ...(r.body ? { body: r.body.replace("{tenant}", claims.tenantId) } : {})
    });
    const text = await res.text();
    return { status: res.status, text };
  }, { method, path, headers, body: body ? JSON.stringify(body) : "" });
  console.log(new Date().toISOString(), method, path, reply.status, reply.text.slice(0, Number(process.env["E2E_PRINT"] ?? "600")));
  try { return { status: reply.status, body: JSON.parse(reply.text) }; } catch { return { status: reply.status, body: reply.text }; }
}

/** E2E_REQUESTS is a JSON file of [method, path, body?, headers?]; E2E_WATCH_RUN polls a deployment run until it ends. */
async function apiPhase(page: Page): Promise<void> {
  const file = process.env["E2E_REQUESTS"];
  let run = process.env["E2E_WATCH_RUN"] ?? "";
  if (file) {
    for (const [method, path, body, headers] of JSON.parse(fs.readFileSync(file, "utf8")) as [string, string, unknown?, Record<string, string>?][]) {
      const reply = await api(page, method, path, body ?? undefined, headers ?? {});
      if (/deployments(\/[^/]*)?(:rollback|\/rollback)?$/.test(path) && method === "POST") run = reply.body?.data?.id ?? run;
    }
  }
  let last = "";
  while (run) {
    const reply = await page.evaluate(async (id) => {
      const token = (JSON.parse(window.localStorage.getItem("idp-session") ?? "{}") as { token?: string }).token ?? "";
      const claims = JSON.parse(atob((token.split(".")[1] ?? "").replaceAll("-", "+").replaceAll("_", "/"))) as { tenantId: string };
      const res = await fetch(`/api/v1/deployments/${id}?tenant_id=${claims.tenantId}`, { headers: { Authorization: `Bearer ${token}`, "X-Tenant-ID": claims.tenantId } });
      return await res.json();
    }, run);
    const data = reply?.data;
    const line = `${data?.status} ${(data?.stages ?? []).map((st: any) => `${st.stage}=${st.status}`).join(" ")}`;
    if (line !== last) console.log(new Date().toISOString(), run, line);
    last = line;
    if (!data || ["READY", "BLOCKED", "FAILED"].includes(data.status)) {
      fs.writeFileSync(`${OUT}/run-${run}.json`, JSON.stringify(reply, null, 1));
      break;
    }
    await page.waitForTimeout(4_000);
  }
}

/** The one-click Deploy card: repository, service and environment, with the namespace overridden under More options. */
async function quickDeploy(page: Page): Promise<void> {
  const card = page.getByRole("button", { name: "Deploy", exact: true }).first();
  await page.waitForLoadState("networkidle");
  await pick(page, /^Repository/, /internal-developer-platform/);
  await expect(page.getByText(/Commit [0-9a-f]{8}/).first()).toBeVisible({ timeout: 120_000 });
  await pick(page, /^Service(?! name)/, /demo-service \(examples/);
  await pick(page, /^Environment/, /^dev$/i);
  // The section is forced open while a detail is missing, so it is clicked only when it is closed.
  if (!(await page.getByRole("textbox", { name: "Namespace" }).isVisible())) await page.getByRole("button", { name: /More options/ }).click();
  await page.getByRole("textbox", { name: "Namespace" }).fill(process.env["E2E_NAMESPACE"] ?? "demo-e2e");
  await record(page, "deploy-form");
  await expect(card).toBeEnabled({ timeout: 60_000 });
  await card.click();
  console.log(new Date().toISOString(), "deploy clicked");
  await page.waitForTimeout(5_000);
  await record(page, "deploy-started");
  await expect(card).toBeEnabled({ timeout: 700_000 });
  await record(page, "deploy-finished");
}

const historyTab = (page: Page) => page.getByRole("tab", { name: /Run History/ });

/** Proof the deployment works for a person: history says Ready, its details open, and the app's address answers. */
async function openDeployedApp(page: Page): Promise<void> {
  await page.reload();
  await historyTab(page).click();
  const newest = page.getByRole("row").filter({ hasText: "demo-service" }).filter({ has: page.getByRole("button", { name: "Details" }) }).first();
  await expect(newest).toContainText("Ready", { timeout: 120_000 });
  await newest.getByRole("button", { name: "Details" }).click();
  const details = page.getByRole("dialog").first();
  const address = details.getByRole("link", { name: /^https?:\/\/demo-service\.localhost/ }).first();
  await expect(address).toBeVisible({ timeout: 120_000 });
  const url = (await address.getAttribute("href")) ?? "";
  await page.waitForTimeout(4_000);
  await page.mouse.wheel(0, 900);
  await page.waitForTimeout(4_000);
  const reply = await page.goto(url);
  expect(reply?.status(), `GET ${url}`).toBe(200);
  await page.waitForTimeout(5_000);
}

/** Run History: "again" releases the newest ready run with two replicas, "rollback" returns it to the release before. */
async function fromHistory(page: Page): Promise<void> {
  await page.waitForLoadState("networkidle");
  await historyTab(page).click();
  const newest = page.getByRole("row").filter({ hasText: "demo-service" }).filter({ hasText: "Ready" }).filter({ has: page.getByRole("button", { name: "Start / restart" }) }).first();
  await expect(newest).toBeVisible({ timeout: 120_000 });
  await record(page, `${PHASE}-history`);
  const answered = page.waitForResponse((r) => r.request().method() === "POST" && /\/api\/v1\/deployments(\/|\?|$)/.test(r.url()), { timeout: 600_000 });
  if (PHASE === "again") {
    await newest.getByRole("button", { name: "Start / restart" }).click();
    await page.getByRole("dialog").getByRole("textbox", { name: /Replicas/i }).fill("2");
    await record(page, "again-dialog");
    await page.getByRole("dialog").getByRole("button", { name: "Start / restart" }).click();
  } else {
    await newest.getByRole("button", { name: /^Roll back/ }).first().click();
    const dialog = page.getByRole("dialog");
    await dialog.getByRole("textbox", { name: /reason/i }).or(dialog.getByRole("combobox", { name: /reason/i })).first().click();
    await page.getByRole("option").first().click();
    await record(page, "rollback-dialog");
    await dialog.getByRole("button", { name: /roll ?back/i }).last().click();
  }
  console.log(new Date().toISOString(), PHASE, "confirmed");
  const reply = await answered;
  console.log(new Date().toISOString(), reply.status(), (await reply.text()).slice(0, 1500));
}

test("deploy chain phase", async ({ page }) => {
  test.setTimeout(900_000);
  page.setDefaultTimeout(60_000);
  try {
    if (PHASE === "deploy") {
      await quickDeploy(page);
      await openDeployedApp(page);
    } else if (PHASE === "again" || PHASE === "rollback") {
      await fromHistory(page);
      await openDeployedApp(page);
    } else if (PHASE === "api") {
      await apiPhase(page);
    } else {
      await page.waitForLoadState("networkidle");
      for (const name of (process.env["E2E_CLICKS"] ?? "").split("|").filter(Boolean)) {
        await page.getByRole("tab", { name: new RegExp(name) }).or(page.getByRole("button", { name: new RegExp(name) })).first().click();
        await page.waitForLoadState("networkidle");
      }
    }
  } finally {
    await record(page, `${PHASE}-end`);
  }
  expect(calls.length).toBeGreaterThan(0);
});
