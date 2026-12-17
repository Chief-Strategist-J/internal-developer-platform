/**
 * ================================================================================
 * PORTAL SHELL PAGE OBJECT (AUTH, RESPONSIVE DRAWER, MODULE NAVIGATION)
 * ================================================================================
 * Drives global portal header, dark mode, search filter, mobile/tablet drawer,
 * and module navigation using semantic roles and labels only.
 * ================================================================================
 */

import { expect, type Locator, type Page } from "@playwright/test";
import { TEST_PARAMS } from "../../support/journey_context";
import { BasePage } from "../base_page";
import { FeatureShellComponent } from "../components/feature_shell_component";
import { StatusTimelineComponent } from "../components/status_timeline_component";

export class PortalShellPage extends BasePage {
  public readonly featureShell: FeatureShellComponent;
  public readonly statusTimeline: StatusTimelineComponent;

  public constructor(page: Page) {
    super(page);
    this.featureShell = new FeatureShellComponent(page);
    this.statusTimeline = new StatusTimelineComponent(page);
  }

  public signInButton(): Locator {
    return this.page.getByRole("banner").getByRole("button", { name: "Sign in" });
  }

  public signOutButton(): Locator {
    return this.page.getByRole("banner").getByRole("button", { name: "Sign out" });
  }

  public darkModeButton(): Locator {
    return this.page.getByRole("button", { name: "Toggle dark mode" });
  }

  public navToggleButton(): Locator {
    return this.page.getByRole("button", { name: "Toggle navigation" });
  }

  public searchInput(): Locator {
    return this.page.getByLabel("Search features");
  }

  public async signIn(): Promise<string> {
    const signOut = this.signOutButton();
    if (await signOut.isVisible().catch(() => false)) {
      return this.readSessionToken();
    }
    await expect(this.signInButton()).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
    await this.signInButton().click();
    await expect(signOut).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
    return this.readSessionToken();
  }

  public async signOut(): Promise<void> {
    await expect(this.signOutButton()).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
    await this.signOutButton().click();
    await expect(this.signInButton()).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
  }

  public async readSessionToken(): Promise<string> {
    return this.page.evaluate(() => {
      const raw = window.localStorage.getItem("idp-session");
      if (!raw) return "";
      try {
        const parsed = JSON.parse(raw) as { token?: string };
        return parsed.token ?? "";
      } catch {
        return "";
      }
    });
  }

  public async openNavigationIfCollapsed(): Promise<void> {
    const burger = this.navToggleButton();
    if (await burger.isVisible().catch(() => false)) {
      const expanded = await burger.getAttribute("aria-expanded").catch(() => null);
      if (expanded !== "true") {
        await burger.click();
      }
      await expect(this.searchInput()).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
    }
  }

  public async navigateToModule(moduleId: string, expectedTitle: string, navLabel?: string): Promise<void> {
    await this.openNavigationIfCollapsed();
    const labelText = navLabel ?? expectedTitle;
    const navButton = this.page.getByRole("navigation").getByRole("button", { name: new RegExp(`^${labelText}(\\s+Soon)?$`, "i") }).first();
    if (await navButton.isVisible().catch(() => false)) {
      await navButton.click();
    } else {
      await this.page.evaluate((id) => {
        window.location.hash = id;
      }, moduleId);
    }
    await expect(this.featureShell.titleHeading()).toHaveText(expectedTitle, {
      timeout: TEST_PARAMS.pollTotalTimeoutMs
    });
  }

  public async toggleColorScheme(): Promise<"light" | "dark"> {
    await this.darkModeButton().click();
    const scheme = await this.page.evaluate(() => {
      return document.documentElement.getAttribute("data-mantine-color-scheme") === "dark" ? "dark" : "light";
    });
    return scheme;
  }
}
