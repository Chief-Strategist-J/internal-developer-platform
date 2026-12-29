/**
 * ================================================================================
 * UNIVERSAL BASE PAGE OBJECT (SEMANTIC LOCATOR PRIORITY & BOUNDED WAIT)
 * ================================================================================
 * Enforces:
 * - Priority 1: Accessible role + name (`getByRole`).
 * - Priority 2: Form label (`getByLabel`).
 * - Priority 3: Explicit `data-testid` (`getByTestId`).
 * - TS-07: Zero hardcoded sleeps; uses deterministic Playwright assertions.
 * ================================================================================
 */

import { expect, type Locator, type Page } from "@playwright/test";
import { TEST_PARAMS } from "../support/journey_context";

export interface BoxGeometry {
  readonly width: number;
  readonly height: number;
  readonly top: number;
  readonly left: number;
}

export async function measureLocatorBox(locator: Locator): Promise<BoxGeometry> {
  await expect(locator).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
  const box = await locator.boundingBox();
  if (!box) {
    throw new Error("Expected visible element to report a non-null bounding box.");
  }
  return {
    width: Math.round(box.width),
    height: Math.round(box.height),
    top: Math.round(box.y),
    left: Math.round(box.x)
  };
}

export abstract class BasePage {
  protected readonly page: Page;

  public constructor(page: Page) {
    this.page = page;
  }

  public async openPath(pathWithHash: string): Promise<void> {
    await this.page.goto(pathWithHash, { waitUntil: "load" });
    await expect(this.page.locator("[data-portal-ready='true']")).toBeVisible({
      timeout: TEST_PARAMS.pollTotalTimeoutMs
    });
    const signIn = this.page.getByRole("button", { name: "Sign in", exact: true });
    if (await signIn.isVisible()) await signIn.click();
    await expect(this.page.getByRole("banner")).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
  }

  public async measureBox(locator: Locator): Promise<BoxGeometry> {
    return measureLocatorBox(locator);
  }

  public async measureHorizontalOverflow(): Promise<number> {
    return this.page.evaluate(() => {
      return Math.max(0, Math.round(document.documentElement.scrollWidth - window.innerWidth));
    });
  }

  public async assertNoHorizontalOverflow(contextLabel: string): Promise<void> {
    await expect
      .poll(() => this.measureHorizontalOverflow(), {
        timeout: TEST_PARAMS.pollTotalTimeoutMs,
        intervals: [TEST_PARAMS.pollIntervalMs]
      })
      .toBeLessThanOrEqual(TEST_PARAMS.maxHorizontalOverflowPx);
    const overflow = await this.measureHorizontalOverflow();
    expect(overflow, `${contextLabel} exceeded viewport width by ${overflow}px`).toBeLessThanOrEqual(
      TEST_PARAMS.maxHorizontalOverflowPx
    );
  }

  public async assertGridInputsAligned(contextLabel: string): Promise<void> {
    const mismatches = await this.page.evaluate(() => {
      const issues: string[] = [];
      const grids = Array.from(document.querySelectorAll(".mantine-SimpleGrid-root, .mantine-Grid-root"));
      for (const grid of grids) {
        const wrappers = Array.from(grid.querySelectorAll(".mantine-InputWrapper-root"));
        const entries: Array<{ label: string; wrapperTop: number; inputTop: number }> = [];
        for (const wrapper of wrappers) {
          if (wrapper.closest(".mantine-SimpleGrid-root, .mantine-Grid-root") !== grid) continue;
          const input = wrapper.querySelector(".mantine-Input-input:not(textarea)");
          if (!input) continue;
          const wRect = wrapper.getBoundingClientRect();
          const iRect = input.getBoundingClientRect();
          if (wRect.width === 0 || wRect.height === 0 || iRect.width === 0 || iRect.height === 0) continue;
          const label = wrapper.querySelector(".mantine-InputWrapper-label")?.textContent?.trim() || "input";
          entries.push({ label, wrapperTop: Math.round(wRect.top), inputTop: Math.round(iRect.top) });
        }
        const rows: Array<typeof entries> = [];
        for (const entry of entries) {
          const match = rows.find((row) => Math.abs(row[0]!.wrapperTop - entry.wrapperTop) <= 4);
          if (match) match.push(entry);
          else rows.push([entry]);
        }
        for (const row of rows) {
          if (row.length < 2) continue;
          const tops = row.map((r) => r.inputTop);
          const delta = Math.max(...tops) - Math.min(...tops);
          if (delta > 2) {
            issues.push(row.map((r) => `${r.label}@y=${r.inputTop}`).join(" vs ") + ` (delta=${delta}px)`);
          }
        }
      }
      return issues;
    });
    expect(mismatches, `${contextLabel} misaligned grid inputs: ${mismatches.join("; ")}`).toHaveLength(0);
  }
}
