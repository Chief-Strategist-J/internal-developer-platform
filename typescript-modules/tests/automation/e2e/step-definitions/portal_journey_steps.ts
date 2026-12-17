/**
 * ================================================================================
 * BDD STEP DEFINITIONS FOR PORTAL SEQUENTIAL USER JOURNEY
 * ================================================================================
 * Maps Gherkin steps in `journeys/portal-all-modules.feature` to semantic
 * Page Objects, asserting UI state, cross-page pixel lock, and backend API state.
 * ================================================================================
 */

import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { MasterDataPageObject } from "../page-objects/portal/master_data_page";
import { PortalShellPage } from "../page-objects/portal/portal_shell_page";
import { ServiceCatalogPage } from "../page-objects/portal/service_catalog_page";
import { JourneyContext, PORTAL_MODULES, TEST_PARAMS } from "../support/journey_context";

export class PortalJourneySteps {
  private readonly page: Page;
  private readonly request: APIRequestContext;
  private readonly context: JourneyContext;
  private readonly shell: PortalShellPage;
  private readonly catalog: ServiceCatalogPage;
  private readonly masterData: MasterDataPageObject;
  private readonly consoleErrors: string[] = [];
  private readonly pageErrors: string[] = [];
  private baselineHeaderHeight = 0;
  private baselineStatusHeight = 0;

  public constructor(page: Page, request: APIRequestContext, context: JourneyContext) {
    this.page = page;
    this.request = request;
    this.context = context;
    this.shell = new PortalShellPage(page);
    this.catalog = new ServiceCatalogPage(page);
    this.masterData = new MasterDataPageObject(page);
  }

  public async givenPortalLoadedCleanly(): Promise<void> {
    this.page.on("console", (msg) => {
      if (msg.type() === "error") {
        this.consoleErrors.push(msg.text());
      }
    });
    this.page.on("pageerror", (err) => {
      this.pageErrors.push(err.message);
    });
    await this.shell.openPath("/#cluster-overview");
    await this.shell.assertNoHorizontalOverflow("initial load");
  }

  public async whenUserSignsIn(): Promise<void> {
    const token = await this.shell.signIn();
    expect(token.length, "Expected JWT session token after sign-in").toBeGreaterThan(20);
    this.context.authToken = token;
  }

  public async whenUserNavigatesAllModulesSequentially(): Promise<void> {
    for (const mod of PORTAL_MODULES) {
      await this.shell.navigateToModule(mod.id, mod.name, mod.navName);
      await this.shell.assertNoHorizontalOverflow(`module ${mod.id}`);
      const headerBox = await this.shell.featureShell.measureHeaderGeometry();
      const statusBox = await this.shell.statusTimeline.measureStatusGeometry();
      await this.shell.assertGridInputsAligned(`module ${mod.id}`);
      if (this.baselineHeaderHeight === 0) {
        this.baselineHeaderHeight = headerBox.height;
        this.baselineStatusHeight = statusBox.height;
      } else {
        expect(
          Math.abs(headerBox.height - this.baselineHeaderHeight),
          `Header card height drifted on ${mod.id}: expected ${this.baselineHeaderHeight}px, got ${headerBox.height}px`
        ).toBeLessThanOrEqual(TEST_PARAMS.maxCrossPageHeightDeltaPx);
        expect(
          Math.abs(statusBox.height - this.baselineStatusHeight),
          `Status card height drifted on ${mod.id}: expected ${this.baselineStatusHeight}px, got ${statusBox.height}px`
        ).toBeLessThanOrEqual(TEST_PARAMS.maxCrossPageHeightDeltaPx);
      }
    }
  }

  public async whenUserRegistersSyntheticService(): Promise<void> {
    await this.shell.navigateToModule("service-catalog", "Service catalog");
    const serviceId = this.context.uniqueIdentifier("svc");
    const serviceName = `E2E Service ${this.context.runTokenSuffix}`;
    this.context.createdServiceId = serviceId;
    await this.catalog.registerService({
      id: serviceId,
      name: serviceName,
      ownerEmail: `platform-${this.context.runTokenSuffix}@example.test`
    });
    await this.catalog.assertServiceVisibleInTable(serviceId, serviceName);
    await this.context.verifyServiceExistsInApi(this.request, serviceId);
  }

  public async whenUserExercisesClusterOverviewTabs(): Promise<void> {
    await this.shell.navigateToModule("cluster-overview", "Cluster overview");
    for (const label of ["Cluster", "Network", "Volumes", "Workloads", "Footprint", "Apps"]) {
      const tab = this.page.getByRole("tab", { name: label, exact: true });
      if (await tab.isVisible().catch(() => false)) {
        await tab.click();
        await this.shell.assertNoHorizontalOverflow(`cluster-overview tab ${label}`);
      }
    }
  }

  public async whenUserExercisesAutomatedRollback(): Promise<void> {
    await this.shell.navigateToModule("automated-rollback", "Automated rollback", "Rollback");
    await this.shell.featureShell.selectTab("Settings");
    await this.shell.featureShell.selectTab("History");
    await this.shell.featureShell.selectTab("Roll back now");
    await this.shell.assertNoHorizontalOverflow("automated-rollback console");
  }

  public async whenUserAddsMasterDataEntry(): Promise<void> {
    await this.shell.navigateToModule("master-data", "Master data");
    const entry = this.context.uniqueIdentifier("e2e-svc-opt");
    this.context.createdMasterEntry = entry;
    await this.masterData.addApproverRoleSuggestion(entry);
    await this.page.reload({ waitUntil: "load" });
    await expect(this.page.locator("[data-portal-ready='true']")).toBeVisible({
      timeout: TEST_PARAMS.pollTotalTimeoutMs
    });
    await this.shell.navigateToModule("master-data", "Master data");
    await expect(this.page.getByText(entry, { exact: true })).toBeVisible({
      timeout: TEST_PARAMS.pollTotalTimeoutMs
    });
  }

  public async whenUserTestsValidationBoundary(): Promise<void> {
    await this.shell.navigateToModule("service-catalog", "Service catalog");
    await this.shell.featureShell.selectTab("Settings");
    await this.shell.featureShell.selectTab("Console");
    const submit = this.page.getByRole("button", { name: "Register", exact: true });
    await submit.click();
    const invalidCount = await this.page.locator("input:invalid").count();
    expect(invalidCount).toBeGreaterThan(0);
  }

  public async whenUserTogglesThemeAndSignsOut(): Promise<void> {
    const firstScheme = await this.shell.toggleColorScheme();
    const secondScheme = await this.shell.toggleColorScheme();
    expect(firstScheme).not.toBe(secondScheme);
    await this.shell.signOut();
    await this.shell.navigateToModule("deployment-strategies", "Deployment strategies");
    await expect(this.page.getByText("Sign in to", { exact: false }).first()).toBeVisible({
      timeout: TEST_PARAMS.pollTotalTimeoutMs
    });
  }

  public assertZeroRuntimeErrors(): void {
    expect(this.pageErrors, `Uncaught page errors: ${this.pageErrors.join("; ")}`).toHaveLength(0);
    const nonAuthConsoleErrors = this.consoleErrors.filter((line) => !line.includes("401"));
    expect(nonAuthConsoleErrors, `Console errors: ${nonAuthConsoleErrors.join("; ")}`).toHaveLength(0);
  }
}
