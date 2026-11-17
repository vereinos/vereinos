import { expect, test, type Page } from '@playwright/test';
import { pace } from './core.ts';
import { texts } from './i18n.ts';

// Critical administration only on a computer (docs/nur-am-computer.md): in
// the mobile projects the core flows open the exception before they use a
// locked action, as a person on a phone would.

const t = texts('app');

/** Whether the test runs in a mobile project (playwright.config.ts). */
export function onPhone(): boolean {
  return test.info().project.name.startsWith('mobile-');
}

/**
 * In a mobile project: the notice of area is there; the flow opens the
 * exception and waits until the notice has gone. On a computer: there is
 * no notice. The exception holds for the tab, so a reload or another page
 * of the same area keeps it.
 *
 * The core keeps 30 entries per account and hour, and every flow signs in
 * as the same administrator. Flows that play the core with page.route
 * anyway pass played: true, and the answer 204 is played as well; the
 * others reach the real endpoint, paced like every POST under
 * /api/v1/auth (pace).
 */
export async function desktopView(page: Page, area: string, { played = false }: { played?: boolean } = {}): Promise<void> {
  const notice = page.locator(`[data-desktop-only="${area}"]`);
  if (!onPhone()) {
    await expect(notice).toHaveCount(0);
    return;
  }
  await expect(notice).toBeVisible();
  if (played) await page.route('**/api/v1/auth/desktop-view', (route) => route.fulfill({ status: 204 }));
  else await pace(1);
  await notice.getByRole('button', { name: t('desktopOnly.open') }).click();
  const ask = page.getByRole('alertdialog', { name: t('desktopOnly.confirm.title') });
  await ask.getByRole('button', { name: t('desktopOnly.confirm.submit') }).click();
  await expect(notice).toHaveCount(0);
}
