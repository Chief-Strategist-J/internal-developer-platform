/**
 * ================================================================================
 * ZERO-IMAGE VISUAL & LAYOUT REGRESSION SUITE (ALL SCREENS, SUB-TABS, & DIALOGS)
 * ================================================================================
 * Verifies visual consistency across Mobile (390x844), Tablet (768x1024), and
 * Desktop (1440x900) without generating or committing screenshot PNG artifacts:
 * - All 28 portal modules and FeaturePage tabs (Console, Settings, History, Create & Run).
 * - All module sub-tabs (Cluster Overview, Deployments, Identity, Source Control).
 * - Interactive dialogs and popovers (Register Cluster, Manual Modes, Connect tools).
 * - Zero horizontal overflow, pixel-aligned grid inputs, zero <style> leaks,
 *   highlighted table headers, zero box-shadows, and light/dark scheme parity.
 * ================================================================================
 */

import { expect, test, type Page } from "@playwright/test";
import { PortalShellPage } from "../automation/e2e/page-objects/portal/portal_shell_page";
import { PORTAL_MODULES, TEST_PARAMS } from "../automation/e2e/support/journey_context";

async function assertCleanVisualContracts(page: Page, contextLabel: string): Promise<void> {
  const issues = await page.evaluate(() => {
    const problems: string[] = [];

    const gridStyles = Array.from(document.querySelectorAll(".mantine-SimpleGrid-root > style, .mantine-Grid-root > style"));
    for (const styleEl of gridStyles) {
      const styleRect = styleEl.getBoundingClientRect();
      if (getComputedStyle(styleEl).display !== "none" || styleRect.width > 0 || styleRect.height > 0) {
        problems.push("visible <style> element inside grid container");
      }
    }

    const bodyText = document.body.innerText || "";
    if (/\.__m__-[A-Za-z0-9_-]+\s*\{/.test(bodyText)) {
      problems.push("raw Mantine inline CSS leaked into visible text");
    }

    const headers = Array.from(document.querySelectorAll("table thead th"));
    for (const th of headers) {
      const rect = th.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) continue;
      const weight = Number.parseInt(getComputedStyle(th).fontWeight, 10);
      if (Number.isFinite(weight) && weight < 600) {
        problems.push(`unhighlighted table header "${th.textContent?.trim() ?? ""}" weight=${weight}`);
      }
    }

    const papers = Array.from(document.querySelectorAll(".mantine-Paper-root, .mantine-Card-root"));
    for (const paper of papers) {
      const rect = paper.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) continue;
      const shadow = getComputedStyle(paper).boxShadow;
      if (shadow && shadow !== "none") {
        problems.push(`unexpected box-shadow on card/paper: ${shadow}`);
      }
    }

    return problems;
  });

  expect(issues, `${contextLabel} visual contract failures: ${issues.join("; ")}`).toHaveLength(0);
}

async function assertOpenDialogGeometry(page: Page, contextLabel: string): Promise<void> {
  const dialog = page.getByRole("dialog").first();
  await expect(dialog).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
  const result = await page.evaluate(() => {
    const dlg = document.querySelector("[role='dialog']");
    if (!dlg) return ["dialog not found"];
    const rect = dlg.getBoundingClientRect();
    const errs: string[] = [];
    if (rect.left < -1 || rect.right > window.innerWidth + 1) {
      errs.push(`dialog horizontal bounds [${Math.round(rect.left)}, ${Math.round(rect.right)}] exceed viewport ${window.innerWidth}`);
    }
    if (rect.top < -1 || rect.bottom > window.innerHeight + 1) {
      errs.push(`dialog vertical bounds [${Math.round(rect.top)}, ${Math.round(rect.bottom)}] exceed viewport ${window.innerHeight}`);
    }
    const title = dlg.querySelector(".mantine-Modal-title, .mantine-Drawer-title");
    if (!title || !title.textContent?.trim()) {
      errs.push("dialog missing visible title");
    }
    return errs;
  });
  expect(result, `${contextLabel} dialog geometry issues: ${result.join("; ")}`).toHaveLength(0);
}

async function verifyScreen(shell: PortalShellPage, page: Page, label: string): Promise<void> {
  await shell.assertNoHorizontalOverflow(label);
  await shell.assertGridInputsAligned(label);
  await assertCleanVisualContracts(page, label);
}

test.describe("Zero-Image Visual Regression: All 28 Portal Screens, Sub-Tabs, & Dialogs", () => {
  test("[VISUAL-ALL-SCREENS] Every portal module and FeaturePage tab maintains alignment, highlighted headers, and zero overflow", async ({
    page
  }, testInfo) => {
    const shell = new PortalShellPage(page);
    await shell.openPath("/#cluster-overview");
    await shell.signIn();

    const headerHeights: number[] = [];
    const statusHeights: number[] = [];
    const tabListHeights: number[] = [];

    for (const mod of PORTAL_MODULES) {
      const label = `${testInfo.project.name}:${mod.id}`;
      await shell.navigateToModule(mod.id, mod.name, mod.navName);
      await verifyScreen(shell, page, label);

      const headerBox = await shell.featureShell.measureHeaderGeometry();
      const statusBox = await shell.statusTimeline.measureStatusGeometry();
      const tabsBox = await shell.measureBox(shell.featureShell.tabList());
      headerHeights.push(headerBox.height);
      statusHeights.push(statusBox.height);
      tabListHeights.push(tabsBox.height);

      const tabs = shell.featureShell.tabList().getByRole("tab");
      const tabCount = await tabs.count();
      for (let i = 0; i < tabCount; i++) {
        const tabLocator = tabs.nth(i);
        if (await tabLocator.isVisible()) {
          const tabText = (await tabLocator.innerText()).trim() || `tab-${i}`;
          await tabLocator.click();
          await verifyScreen(shell, page, `${label}:${tabText}`);
        }
      }
    }

    const baselineHeader = headerHeights[0]!;
    const baselineStatus = statusHeights[0]!;
    const baselineTabs = tabListHeights[0]!;

    for (const h of headerHeights) {
      expect(Math.abs(h - baselineHeader)).toBeLessThanOrEqual(TEST_PARAMS.maxCrossPageHeightDeltaPx);
    }
    for (const h of statusHeights) {
      expect(Math.abs(h - baselineStatus)).toBeLessThanOrEqual(TEST_PARAMS.maxCrossPageHeightDeltaPx);
    }
    for (const h of tabListHeights) {
      expect(Math.abs(h - baselineTabs)).toBeLessThanOrEqual(TEST_PARAMS.maxCrossPageHeightDeltaPx);
    }
  });

  test("[VISUAL-SUBTABS-DIALOGS-DARK] Every sub-tab, dialog, header popover, and dark mode screen maintains visual invariants", async ({
    page
  }, testInfo) => {
    const shell = new PortalShellPage(page);
    await shell.openPath("/#cluster-overview");
    await shell.signIn();

    for (const k8sTab of ["Applications", "Cluster", "Network", "Volumes", "Workloads and events", "Where is my app", "Manage clusters"]) {
      const tab = page.getByRole("tab", { name: new RegExp(`^${k8sTab}$`, "i") }).first();
      if (await tab.isVisible().catch(() => false)) {
        await tab.click();
        await verifyScreen(shell, page, `${testInfo.project.name}:cluster-overview:${k8sTab}`);
      }
    }

    const registerClusterBtn = page.getByRole("button", { name: /Create \/ Register Cluster/i });
    if (await registerClusterBtn.isVisible().catch(() => false)) {
      await registerClusterBtn.click();
      await assertOpenDialogGeometry(page, `${testInfo.project.name}:register-cluster-dialog`);
      await shell.assertGridInputsAligned(`${testInfo.project.name}:register-cluster-dialog`);
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toHaveCount(0);
    }

    const dockerModeRadio = page.getByRole("radio", { name: /Docker/i });
    if (await dockerModeRadio.isVisible().catch(() => false)) {
      await dockerModeRadio.click();
      await verifyScreen(shell, page, `${testInfo.project.name}:cluster-overview:docker`);
      for (const dockerTab of ["Containers", "Images", "Networks", "Volumes", "Settings"]) {
        const dTab = page.getByRole("tab", { name: new RegExp(`^${dockerTab}`, "i") }).first();
        if (await dTab.isVisible().catch(() => false)) {
          await dTab.click();
          await verifyScreen(shell, page, `${testInfo.project.name}:docker:${dockerTab}`);
        }
      }
      const registerHostBtn = page.getByRole("button", { name: /Register Docker host|Add host/i }).first();
      if (await registerHostBtn.isVisible().catch(() => false)) {
        await registerHostBtn.click();
        await assertOpenDialogGeometry(page, `${testInfo.project.name}:register-host-dialog`);
        await page.keyboard.press("Escape");
        await expect(page.getByRole("dialog")).toHaveCount(0);
      }
    }

    await shell.navigateToModule("deployment-orchestrator", "Deployments");
    for (const subTab of ["Deploy", "Build & Run Process", "Run History"]) {
      const tab = page.getByRole("tab", { name: new RegExp(`^${subTab}`, "i") }).first();
      await expect(tab).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
      await tab.click();
      await verifyScreen(shell, page, `${testInfo.project.name}:deployment-orchestrator:${subTab}`);
    }
    await page.getByRole("tab", { name: "Manual deploy" }).click();
    const deployTab = page.getByRole("tab", { name: /^Build and deploy/i }).first();
    if (await deployTab.isVisible().catch(() => false)) {
      await deployTab.click();
      for (const createBtnLabel of [/Add service|New service|Create service/i, /Add environment|New environment|Create environment/i]) {
        const btn = page.getByRole("button", { name: createBtnLabel }).first();
        if ((await btn.isVisible().catch(() => false)) && (await btn.isEnabled().catch(() => false))) {
          await btn.click();
          await assertOpenDialogGeometry(page, `${testInfo.project.name}:deploy-create-dialog`);
          await shell.assertGridInputsAligned(`${testInfo.project.name}:deploy-create-dialog`);
          await page.keyboard.press("Escape");
          await expect(page.getByRole("dialog")).toHaveCount(0);
        }
      }
    }

    await shell.navigateToModule("automated-rollback", "Automated rollback", "Rollback");
    const manualBtn = page.getByRole("button", { name: /Enter the details manually/i });
    if (await manualBtn.isVisible().catch(() => false)) {
      await manualBtn.click();
      await verifyScreen(shell, page, `${testInfo.project.name}:automated-rollback:manual`);
    }
    const newReasonBtn = page.getByRole("button", { name: /New reason|Create reason/i }).first();
    if ((await newReasonBtn.isVisible().catch(() => false)) && (await newReasonBtn.isEnabled().catch(() => false))) {
      await newReasonBtn.click();
      await assertOpenDialogGeometry(page, `${testInfo.project.name}:rollback-reason-dialog`);
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toHaveCount(0);
    }

    await shell.navigateToModule("deployment-strategies", "Deployment strategies");
    const strategyManualBtn = page.getByRole("button", { name: /Enter workload and image manually/i });
    if (await strategyManualBtn.isVisible().catch(() => false)) {
      await strategyManualBtn.click();
      await verifyScreen(shell, page, `${testInfo.project.name}:deployment-strategies:manual`);
    }
    const newStrategyBtn = page.getByRole("button", { name: /New strategy|Create strategy/i }).first();
    if ((await newStrategyBtn.isVisible().catch(() => false)) && (await newStrategyBtn.isEnabled().catch(() => false))) {
      await newStrategyBtn.click();
      await assertOpenDialogGeometry(page, `${testInfo.project.name}:new-strategy-dialog`);
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toHaveCount(0);
    }

    await shell.navigateToModule("source-control-integration", "Source control integration");
    for (const scmTab of ["Connections", "Repositories", "Commits", "Workflows", "Local Git", "Dead Letter Queue"]) {
      const tab = page.getByRole("tab", { name: new RegExp(`^${scmTab}`, "i") }).first();
      if (await tab.isVisible().catch(() => false)) {
        await tab.click();
        await verifyScreen(shell, page, `${testInfo.project.name}:scm:${scmTab}`);
      }
    }

    await shell.navigateToModule("identity-integration", "Identity");
    for (const idTab of ["Issuers & Mappings", "SCIM & WIF", "Audit"]) {
      const tab = page.getByRole("tab", { name: new RegExp(`^${idTab}`, "i") }).first();
      if (await tab.isVisible().catch(() => false)) {
        await tab.click();
        await verifyScreen(shell, page, `${testInfo.project.name}:identity-integration:${idTab}`);
      }
    }

    for (const headerTool of ["Connect GitHub", "Connect Infra", "Dev tools"]) {
      if (testInfo.project.name !== "desktop") await shell.openNavigationIfCollapsed();
      const trigger = page.getByRole("button", { name: headerTool }).first();
      if (await trigger.isVisible().catch(() => false)) {
        await trigger.click();
        await shell.assertNoHorizontalOverflow(`${testInfo.project.name}:popover:${headerTool}`);
        await page.keyboard.press("Escape");
      }
    }

    const scheme = await shell.toggleColorScheme();
    expect(scheme).toBe("dark");
    await shell.navigateToModule("deployment-orchestrator", "Deployments");
    await verifyScreen(shell, page, `${testInfo.project.name}:dark:deployment-orchestrator`);
    await shell.navigateToModule("deployment-strategies", "Deployment strategies");
    await verifyScreen(shell, page, `${testInfo.project.name}:dark:deployment-strategies`);
    await shell.navigateToModule("automated-rollback", "Automated rollback", "Rollback");
    await verifyScreen(shell, page, `${testInfo.project.name}:dark:automated-rollback`);
  });
});
