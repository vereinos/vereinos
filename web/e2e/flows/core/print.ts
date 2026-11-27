import { expect, type Locator, type Page } from '@playwright/test';

/**
 * The page on paper (emulateMedia print): sheet visible, no top bar, no
 * navigation, a light colour scheme so the text is dark on light. During it
 * runs, then back on screen the colour scheme is the one from before.
 */
export async function expectPaper(page: Page, sheet: Locator, during?: () => Promise<void>): Promise<void> {
  const scheme = () => page.evaluate(() => getComputedStyle(document.documentElement).colorScheme);
  const before = await scheme();
  await page.emulateMedia({ media: 'print' });
  try {
    await expect(sheet).toBeVisible();
    await expect(page.locator('vos-topbar')).toBeHidden();
    for (const nav of await page.locator('nav').all()) await expect(nav).toBeHidden();
    expect(await scheme()).toBe('light');
    if (during) await during();
  } finally {
    await page.emulateMedia({ media: null });
  }
  expect(await scheme()).toBe(before);
}
