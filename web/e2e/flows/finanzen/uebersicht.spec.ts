import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { accountLabel, BANK, bookIt, expectHelp, input, menu, openMenuEntry, plain, signIn, slot, t } from './steps.ts';

/** Clicks and returns the window the click opens (a page to print as blob: URL). */
async function popupOf(page: Page, click: () => Promise<void>): Promise<Page> {
  const popup = page.waitForEvent('popup');
  await click();
  return popup;
}

/** Waits for the page in the new window, checks that it has no way back and that it says text, and closes it. */
async function expectPrintout(win: Page, text: string): Promise<void> {
  await win.waitForURL(/^blob:/);
  await win.waitForLoadState('load');
  expect(await win.evaluate(() => window.opener)).toBeNull();
  await expect(win.locator('body')).toContainText(text);
  // The style of the page holds under the CSP of the shell (its hash): report.css sets max-width 60rem.
  expect(await win.evaluate(() => getComputedStyle(document.body).maxWidth)).not.toBe('none');
  await win.close();
}

// The overview of the year after an income: lights as cards with their
// word, the four areas, cost centres, accounts and notes; the cash report
// and the working state open as blob: pages under the CSP of the shell,
// the CSV downloads as finanzen-<year>.csv. Then the cash book with the
// closing balance and "Bestand danach".
test('Übersicht', async ({ page, vos }, info) => {
  test.setTimeout(180_000);
  const n = slot(info);
  const year = Number(day().slice(0, 4));
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.book');
  await input(page, 'form.account').selectOption({ label: accountLabel(BANK) });
  await input(page, 'form.category').selectOption({ label: 'Spenden' });
  await input(page, 'form.amount').fill(`4${n},00`);
  await input(page, 'form.text').fill(`Übersicht-Probe ${n}`);
  await bookIt(page);

  await openMenuEntry(page, 'nav.overview');
  await expect(page.getByRole('heading', { level: 1, name: t('overview.title') })).toBeVisible();
  await expect(page).toHaveURL(/\/overview$/);
  await expectHelp(page.locator('header'), 'uebersicht', t('help.link'), 'finanzen-auswertung');
  for (const key of ['overview.lights.title', 'overview.areas.title', 'overview.costCenters.title', 'overview.accounts.title', 'overview.notes.title']) {
    await expect(page.getByRole('heading', { level: 2, name: t(key), exact: true })).toBeVisible();
  }
  await expect(page.getByRole('heading', { level: 3, name: t('overview.light.name.wgb'), exact: true })).toBeVisible();
  await expect(page.getByText(t('overview.notes.no_tax_advice'), { exact: true })).toBeVisible();
  await expect(menu(page).getByRole('link', { name: t('nav.overview'), exact: true })).toHaveAttribute('aria-current', 'page');
  await vos.check('Übersicht');
  await page.locator('details summary').first().click();
  await vos.check('Übersicht, Kategorien aufgeklappt');

  let win = await popupOf(page, () => page.getByRole('button', { name: t('overview.report'), exact: true }).click());
  await expectPrintout(win, `Kassenbericht ${year}`);
  await expect(page.getByRole('status').filter({ hasText: t('overview.printed') })).toBeVisible();
  win = await popupOf(page, () => page.getByRole('button', { name: t('overview.print'), exact: true }).click());
  await expectPrintout(win, 'Arbeitsstand');
  await vos.check('Übersicht gedruckt');

  const download = page.waitForEvent('download');
  await page.getByRole('button', { name: t('overview.csv'), exact: true }).click();
  const saved = await download;
  expect(saved.suggestedFilename()).toBe(`finanzen-${year}.csv`);
  await saved.delete();
  await expect(page.getByRole('status').filter({ hasText: t('overview.csvDone', { name: `finanzen-${year}.csv` }) })).toBeVisible();

  await openMenuEntry(page, 'nav.ledger');
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
  const [closingHead] = t('ledger.closing', { day: '§', amount: '' }).split('§');
  await expect.poll(async () => plain((await page.locator('main').textContent()) ?? '')).toContain(closingHead!);
  await expect(page.getByText(t('ledger.balanceNote'), { exact: true })).toBeVisible();
  await expectHelp(page.locator('#balance-note'), 'bestand', t('ledger.balanceHelp'), 'finanzen-auswertung');
  await expect(page.getByText(t('ledger.col.balance'), { exact: true }).first()).toBeVisible();
  await vos.check('Kassenbuch mit Bestand');
});
