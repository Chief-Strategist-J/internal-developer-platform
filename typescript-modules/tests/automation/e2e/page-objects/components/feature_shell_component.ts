/**
 * ================================================================================
 * FEATURE SHELL COMPONENT OBJECT (HEADER CARD & TABLIST CONTRACT)
 * ================================================================================
 * Encapsulates the unified FeaturePage top chrome and tab navigation across all
 * 28 portal modules using `data-testid="feature-header-card"` and ARIA roles.
 * ================================================================================
 */

import { expect, type Locator, type Page } from "@playwright/test";
import { TEST_PARAMS } from "../../support/journey_context";
import { measureLocatorBox, type BoxGeometry } from "../base_page";

export class FeatureShellComponent {
  private readonly page: Page;

  public constructor(page: Page) {
    this.page = page;
  }

  public headerCard(): Locator {
    return this.page.getByTestId("feature-header-card");
  }

  public titleHeading(): Locator {
    return this.headerCard().getByRole("heading", { level: 2 });
  }

  public tabList(): Locator {
    return this.headerCard().getByRole("tablist");
  }

  public tab(name: string): Locator {
    return this.tabList().getByRole("tab", { name: new RegExp(`^${name}(\\s+\\d+)?$`) });
  }

  public async selectTab(name: string): Promise<void> {
    const target = this.tab(name);
    await expect(target).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
    await target.click();
    await expect(target).toHaveAttribute("aria-selected", "true");
  }

  public async measureHeaderGeometry(): Promise<BoxGeometry> {
    return measureLocatorBox(this.headerCard());
  }
}
