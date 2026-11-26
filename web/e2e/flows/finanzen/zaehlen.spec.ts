import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { expectHelp, menu, plain, signIn, slot, status, t } from './steps.ts';

/** The field of the pieces of a denomination in cents. */
function pieces(page: Page, cents: number): Locator {
  return page.locator(`#count-${cents}`);
}

/** The bar of the sums at the bottom. */
function sumBar(page: Page): Locator {
  return page.getByRole('region', { name: t('count.result') });
}

/** A cash box of its own with an open till (T<slot>), created on the accounts page unless it is there already. */
async function createTill(page: Page, code: string, name: string): Promise<void> {
  await page.goto('/accounts');
  await expect(page.getByRole('heading', { level: 1, name: t('accounts.title') })).toBeVisible();
  if ((await page.getByText(code, { exact: true }).count()) > 0) return;
  await page.getByRole('button', { name: t('accounts.create'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('accounts.form.createTitle') });
  await dialog.getByLabel(t('accounts.form.code'), { exact: true }).fill(code);
  await dialog.getByLabel(t('accounts.form.name'), { exact: true }).fill(name);
  await dialog.getByRole('radio', { name: t('accounts.kind.CASH'), exact: true }).check();
  await dialog.getByRole('radio', { name: t('accounts.cashMode.OPEN_TILL'), exact: true }).check();
  await dialog.getByRole('button', { name: t('accounts.form.create'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('accounts.created', { code }))).toBeVisible();
}

// A till of its own (open till) counted after the shift: the button in
// the cash book, the pieces with the number pad and Enter to the next
// row, the bar of the sums visible at the bottom, the surplus as the
// takings with bar_sales suggested; saved once, the number large, the
// daily report as a blob: page without opener; the cash book shows the
// takings. Then a shortfall locks "Speichern" with the link to booking.
test('Kasse zählen', async ({ page, vos }, info) => {
  test.setTimeout(180_000);
  const n = slot(info);
  const year = Number(day().slice(0, 4));
  const code = `T${n}`;
  const name = `Theke ${n}`;
  const chip = t('ledger.accountChip', { code, name });
  await signIn(page, vos);
  await createTill(page, code, name);

  await page.goto('/');
  await page.getByRole('button', { name: chip, exact: true }).click();
  await page.getByRole('link', { name: t('ledger.count'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('count.title') })).toBeVisible();
  await expect(page).toHaveURL(/\/count\?account=/);
  await expect(menu(page).getByRole('link', { name: t('nav.ledger'), exact: true })).toHaveAttribute('aria-current', 'page');
  await expectHelp(page.locator('header'), 'zaehlen', t('help.link'), 'finanzen-zaehlen');
  await expect(page.getByRole('button', { name: chip, exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByText(t('count.mode', { mode: t('accounts.cashMode.OPEN_TILL') }), { exact: true })).toBeVisible();
  await expect(page.getByLabel(t('count.day'), { exact: true })).toHaveValue(day());
  await expect(page.getByLabel(t('count.day'), { exact: true })).toHaveAttribute('max', day());
  for (const cents of [50000, 100, 1]) await expect(pieces(page, cents)).toHaveAttribute('inputmode', 'numeric');
  await expect(page.getByRole('button', { name: t('count.save'), exact: true })).toBeDisabled();
  await vos.check('Kasse zählen');

  // Enter goes to the next row; the sums follow at once.
  await pieces(page, 50000).focus();
  await page.keyboard.press('Enter');
  await expect(pieces(page, 20000)).toBeFocused();
  await pieces(page, 2000).fill('2');
  await pieces(page, 50).fill(String(n + 1));
  const counted = 4000 + 50 * (n + 1);
  const amount = (cents: number) => `${Math.trunc(cents / 100)},${String(cents % 100).padStart(2, '0')} €`;
  await expect.poll(async () => plain((await sumBar(page).textContent()) ?? '')).toContain(`${t('count.counted')}${amount(counted)}`);
  // The bar stays in sight while the last rows are typed.
  await pieces(page, 1).focus();
  await expect(sumBar(page)).toBeInViewport();
  await expect(pieces(page, 1)).toBeInViewport();
  await expect(page.getByRole('heading', { level: 2, name: t('count.takingsTitle', { amount: amount(counted) }), exact: true })).toBeVisible();
  await expect(page.getByLabel(t('form.category'), { exact: true })).toHaveValue(/.+/);
  await expect(page.getByLabel(t('form.category'), { exact: true }).locator('option:checked')).toHaveText('Theke, Speisen, Getränke');
  await expectHelp(page.locator('main'), 'tageslosung', t('count.takingsHelp'), 'finanzen-zaehlen');
  await vos.check('Kasse zählen, Tageslosung');

  await page.getByRole('button', { name: t('count.save'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('count.doneTitle') })).toBeVisible();
  const number = (await page.locator('main .text-display-small').textContent())?.trim() ?? '';
  expect(number).toMatch(new RegExp(`^${code}-${year}-\\d{4}$`));
  await vos.check('Gezählt');

  const popup = page.waitForEvent('popup');
  await page.getByRole('button', { name: t('count.printReport'), exact: true }).click();
  const win = await popup;
  await win.waitForURL(/^blob:/);
  await win.waitForLoadState('load');
  expect(await win.evaluate(() => window.opener)).toBeNull();
  await expect(win.locator('body')).toContainText('Kassenbericht Tag');
  await expect(win.locator('body')).toContainText('Kein Kassensystem.');
  await win.close();
  await expect(status(page, t('count.printed'))).toBeVisible();

  await page.getByRole('link', { name: t('count.finish'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
  await expect(page.getByText(number, { exact: true })).toBeVisible();
  await expect(page.getByText(t('ledger.source.COUNT'), { exact: true }).first()).toBeVisible();

  // Counting again: less than the cash book locks saving and links to booking.
  await page.getByRole('link', { name: t('ledger.count'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 2, name: t('count.listTitle', { year }), exact: true })).toBeVisible();
  await expect(page.locator('section[aria-labelledby="counts-title"] li').filter({ hasText: number })).toBeVisible();
  await pieces(page, 1).fill('1');
  const hint = page.locator('#count-negative');
  await expect(hint).toBeVisible();
  await expect(hint.getByRole('link', { name: t('count.toBook'), exact: true })).toHaveAttribute('href', /\/book\?account=/);
  await expect(page.getByRole('button', { name: t('count.save'), exact: true })).toBeDisabled();
  await vos.check('Kasse zählen, Fehlbetrag');
});
