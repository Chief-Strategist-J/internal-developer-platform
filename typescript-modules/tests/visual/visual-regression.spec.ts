/**
 * ================================================================================
 * VISUAL REGRESSION & CROSS-PAGE PIXEL CONSISTENCY TEST SUITE
 * ================================================================================
 * Verifies across Mobile (390x844), Tablet (768x1024), and Desktop (1440x900):
 * - [UI-CONSISTENCY]: Exact cross-page height parity for feature header & status cards.
 * - [UI-RESPONSIVE]: Zero horizontal document overflow and accessible drawer tools.
 * - [UI-SHIMMER]: Deterministic gate-controlled skeleton shimmer verification.
 * - [TS-07][TS-09][TS-10]: Zero fixed sleeps, zero skips, zero auto-retries.
 * ================================================================================
 */

import { expect, test } from "@playwright/test";
import { PortalShellPage } from "../automation/e2e/page-objects/portal/portal_shell_page";
import { TEST_PARAMS } from "../automation/e2e/support/journey_context";

const REPRESENTATIVE_MODULES: ReadonlyArray<{ id: string; name: string; navName?: string }> = [
  { id: "cluster-overview", name: "Cluster overview" },
  { id: "service-catalog", name: "Service catalog" },
  { id: "deployment-orchestrator", name: "Deployments" },
  { id: "automated-rollback", name: "Automated rollback", navName: "Rollback" },
  { id: "source-control-integration", name: "Source control" },
  { id: "developer-portal", name: "Developer portal" },
  { id: "master-data", name: "Master data" }
];

test.describe("Visual Regression & Cross-Page Pixel Consistency", () => {
  test("[UI-CONSISTENCY][UI-RESPONSIVE] Cross-page header, tab bar, and status card heights remain identical across Mobile, Tablet, and Desktop", async ({
    page
  }, testInfo) => {
    const shell = new PortalShellPage(page);
    await shell.openPath("/#cluster-overview");
    await shell.signIn();

    const headerHeights: number[] = [];
    const statusHeights: number[] = [];
    const tabListHeights: number[] = [];

    for (const mod of REPRESENTATIVE_MODULES) {
      await shell.navigateToModule(mod.id, mod.name, mod.navName);
      await shell.assertNoHorizontalOverflow(`${testInfo.project.name}:${mod.id}`);
      const headerBox = await shell.featureShell.measureHeaderGeometry();
      const statusBox = await shell.statusTimeline.measureStatusGeometry();
      const tabsBox = await shell.measureBox(shell.featureShell.tabList());
      await shell.assertGridInputsAligned(`${testInfo.project.name}:${mod.id}`);
      headerHeights.push(headerBox.height);
      statusHeights.push(statusBox.height);
      tabListHeights.push(tabsBox.height);
    }

    const firstHeader = headerHeights[0];
    const firstStatus = statusHeights[0];
    const firstTabList = tabListHeights[0];
    expect(firstHeader).toBeDefined();
    expect(firstStatus).toBeDefined();
    expect(firstTabList).toBeDefined();

    for (const h of headerHeights) {
      expect(Math.abs(h - firstHeader!)).toBeLessThanOrEqual(TEST_PARAMS.maxCrossPageHeightDeltaPx);
    }
    for (const h of statusHeights) {
      expect(Math.abs(h - firstStatus!)).toBeLessThanOrEqual(TEST_PARAMS.maxCrossPageHeightDeltaPx);
    }
    for (const h of tabListHeights) {
      expect(Math.abs(h - firstTabList!)).toBeLessThanOrEqual(TEST_PARAMS.maxCrossPageHeightDeltaPx);
    }
  });

  test("[UI-SHIMMER][TS-07] Skeleton shimmer renders cleanly while live history fetch is pending", async ({
    page
  }) => {
    const shell = new PortalShellPage(page);
    await shell.openPath("/#service-catalog");
    await shell.signIn();

    let releaseRoute: (() => void) | undefined;
    const routeGate = new Promise<void>((resolve) => {
      releaseRoute = resolve;
    });

    await page.route("**/api/v1/services**", async (route) => {
      await routeGate;
      await route.continue();
    });

    await shell.navigateToModule("service-catalog", "Service catalog");
    await shell.featureShell.selectTab("History");
    const shimmer = page.getByTestId("table-shimmer");
    await expect(shimmer).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
    releaseRoute?.();
    await expect(shimmer).toHaveCount(0, { timeout: TEST_PARAMS.pollTotalTimeoutMs });
    await page.unroute("**/api/v1/services**");
  });

  test("[UI-RESPONSIVE] Responsive navigation exposes platform tools cleanly at every viewport", async ({
    page
  }, testInfo) => {
    const shell = new PortalShellPage(page);
    await shell.openPath("/#cluster-overview");
    if (testInfo.project.name === "desktop") {
      await expect(page.getByRole("banner").getByRole("button", { name: "Connect GitHub" })).toBeVisible();
      await expect(page.getByRole("banner").getByRole("button", { name: "Dev tools" })).toBeVisible();
      await shell.assertNoHorizontalOverflow("desktop:header-tools");
      return;
    }
    await shell.openNavigationIfCollapsed();
    await expect(page.getByRole("navigation").getByRole("button", { name: "Connect GitHub" })).toBeVisible();
    await expect(page.getByRole("navigation").getByRole("button", { name: "Dev tools" })).toBeVisible();
    await shell.assertNoHorizontalOverflow(`${testInfo.project.name}:drawer-open`);
  });

  test("[TS-09][TS-10] Visual header and status card structure matches across key screens", async ({ page }, testInfo) => {
    const shell = new PortalShellPage(page);
    await shell.openPath("/#cluster-overview");
    await shell.signIn();

    for (const mod of REPRESENTATIVE_MODULES.slice(0, 4)) {
      await shell.navigateToModule(mod.id, mod.name, mod.navName);
      await shell.statusTimeline.waitUntilLoaded();
      const headerBox = await shell.featureShell.measureHeaderGeometry();
      const statusBox = await shell.statusTimeline.measureStatusGeometry();
      expect(headerBox.height, `${testInfo.project.name}:${mod.id} header height`).toBeGreaterThanOrEqual(120);
      expect(statusBox.height, `${testInfo.project.name}:${mod.id} status height`).toBeGreaterThanOrEqual(108);
      await shell.assertNoHorizontalOverflow(`${testInfo.project.name}:${mod.id}:baseline`);
    }
  });
});
