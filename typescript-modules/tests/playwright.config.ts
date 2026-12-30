/**
 * ================================================================================
 * ARCHITECTURE: PLAYWRIGHT VISUAL REGRESSION & BDD SEQUENTIAL E2E CONFIG
 * ================================================================================
 * Contract compliance:
 * - TS-08: Explicit declared test.* parameters sourced from env/defaults.
 * - TS-10 & TS-EC-01: retries strictly set to 0 (no silent reruns).
 * - TS-30: Uses declared PORTAL_BASE_URL / BACKEND_BASE_URL hostname.
 * - Sequential Journeys: Single-worker serial execution for E2E journeys.
 * ================================================================================
 */

import fs from "node:fs";
import path from "node:path";
import { defineConfig } from "@playwright/test";

function resolveCachedChromiumExecutable(): string | undefined {
  const home = process.env["HOME"];
  if (!home) return undefined;
  const cacheDir = path.join(home, ".cache", "ms-playwright");
  if (!fs.existsSync(cacheDir)) return undefined;
  const dirs = fs.readdirSync(cacheDir).filter((entry) => entry.startsWith("chromium_headless_shell-"));
  const firstDir = dirs[0];
  if (!firstDir) return undefined;
  const candidate = path.join(cacheDir, firstDir, "chrome-headless-shell-linux64", "chrome-headless-shell");
  return fs.existsSync(candidate) ? candidate : undefined;
}

const PORTAL_BASE_URL = process.env["PORTAL_BASE_URL"] ?? "http://localhost:7007";
const POLL_TOTAL_TIMEOUT_MS = Number(process.env["TEST_POLL_TOTAL_TIMEOUT_MS"] ?? "15000");
const JOURNEY_TIMEOUT_MS = Number(process.env["TEST_JOURNEY_TIMEOUT_MS"] ?? "180000");
const CHROMIUM_EXECUTABLE = resolveCachedChromiumExecutable();

export default defineConfig({
  testDir: ".",
  fullyParallel: false,
  workers: 1,
  retries: 0,
  timeout: JOURNEY_TIMEOUT_MS,
  expect: {
    timeout: POLL_TOTAL_TIMEOUT_MS,
    toHaveScreenshot: {
      maxDiffPixelRatio: 0.02,
      animations: "disabled"
    }
  },
  snapshotPathTemplate: "{testDir}/visual/__screenshots__/{projectName}/{testFilePath}/{arg}{ext}",
  reporter: [["list"]],
  use: {
    baseURL: PORTAL_BASE_URL,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    launchOptions: { headless: true, slowMo: Number(process.env["E2E_SLOWMO_MS"] ?? "0"), ...(CHROMIUM_EXECUTABLE ? { executablePath: CHROMIUM_EXECUTABLE } : {}) }
  },
  projects: [
    {
      name: "mobile",
      use: { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true }
    },
    {
      name: "tablet",
      use: { viewport: { width: 768, height: 1024 }, hasTouch: true }
    },
    {
      name: "desktop",
      use: { viewport: { width: 1440, height: 900 } }
    }
  ]
});
