import { expect, test } from '../../src/check.ts';
import type { Locator, Page } from '@playwright/test';
import { bar as topbarText, createApiary, createHive, menu, menuEntry, moreButton, names, openMenuEntry, signIn, t, upToDate } from './steps.ts';

// AK 8/10 of fc01 without "Installieren": sign in, top bar, apiary → hive →
// inspection created, viewed, edited and deleted (delete dialog: focus,
// Escape). Then the module menu (imkerei-navigation): Völker, Lager,
// Futtersorten and back to Stände, without loading the page again; the
// head of Stände has no link to Futtersorten, the menu is the only way.
// The test person may write, sell and print: ten entries, so the first four
// and "Mehr" with Ernten, Honig, Verkauf, Futtersorten, Jahresbilanz and
// Bestandsbuch (sdk/nav.md; flows verkauf, wanderung and bestandsbuch).
const ENTRIES = ['nav.overview', 'nav.apiaries', 'nav.hives', 'nav.inventory'];
const UNDER_MORE = ['nav.harvests', 'nav.honey', 'nav.sales', 'nav.feedTypes', 'nav.yearReport', 'nav.medicineRecords'];

async function expectActive(page: Page, key: string) {
  for (const k of ENTRIES) {
    const entry = menuEntry(page, k);
    if (k === key) await expect(entry).toHaveAttribute('aria-current', 'page');
    else await expect(entry).not.toHaveAttribute('aria-current', 'page');
  }
  if (UNDER_MORE.includes(key)) await expect(moreButton(page)).toHaveAttribute('data-active', 'true');
  else await expect(moreButton(page)).not.toHaveAttribute('data-active', 'true');
}

/** Two boxes overlap when they share more than a rounding error. */
async function overlaps(a: Locator, b: Locator): Promise<boolean> {
  const x = (await a.boundingBox())!;
  const y = (await b.boundingBox())!;
  const w = Math.min(x.x + x.width, y.x + y.width) - Math.max(x.x, y.x);
  const h = Math.min(x.y + x.height, y.y + y.height) - Math.max(x.y, y.y);
  return w > 0.5 && h > 0.5;
}

test('Grundablauf', async ({ page, vos }, info) => {
  const phone = !!info.project.use.isMobile;
  const n = names(info, 'Grundablauf');
  await signIn(page, vos);

  // The menu: four entries and "Mehr", Stände active.
  const nav = menu(page);
  await expect(nav).toBeVisible();
  await expect(nav.getByRole('link')).toHaveText(ENTRIES.map((k) => t(k)));
  await expect(moreButton(page)).toBeVisible();
  await expectActive(page, 'nav.apiaries');
  for (const link of [...(await nav.getByRole('link').all()), moreButton(page)]) {
    const box = (await link.boundingBox())!;
    expect(box.width).toBeGreaterThanOrEqual(48);
    expect(box.height).toBeGreaterThanOrEqual(48);
  }
  const viewport = page.viewportSize()!;
  const navBox = (await nav.boundingBox())!;
  // The top bar spans the whole width, also above the rail (Tailwind's Preflight resets margins).
  const bar = (await page.locator('vos-topbar').boundingBox())!;
  expect(Math.round(bar.x)).toBe(0);
  expect(Math.round(bar.width)).toBe(viewport.width);
  if (phone) {
    expect(Math.round(navBox.y + navBox.height)).toBe(viewport.height);
  } else {
    expect(Math.round(navBox.x)).toBe(0);
    expect(navBox.y).toBeGreaterThanOrEqual(bar.y + bar.height - 0.5);
    const h1 = (await page.getByRole('heading', { level: 1 }).boundingBox())!;
    expect(h1.x).toBeGreaterThanOrEqual(80);
  }
  await vos.check('Menü nach der Anmeldung');
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);

  await page.getByRole('link', { name: t('inspection.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.createTitle') })).toBeVisible();
  await page.getByLabel(t('inspection.field.notes'), { exact: true }).fill('Ruhig, viel Pollen');
  await vos.check('Durchsicht erfassen');
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
  const detail = page.getByRole('heading', { level: 1, name: upToDate('inspection.detailTitle') });
  await expect(detail).toBeVisible();
  await expect(page.getByText('Ruhig, viel Pollen')).toBeVisible();
  await vos.check('Durchsicht ansehen');

  await page.getByRole('link', { name: t('action.edit'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.editTitle') })).toBeVisible();
  await page.getByLabel(t('inspection.field.notes'), { exact: true }).fill('Ruhig, viel Pollen, Weiselzelle');
  await vos.check('Durchsicht bearbeiten');
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(detail).toBeVisible();
  await expect(page.getByText('Ruhig, viel Pollen, Weiselzelle')).toBeVisible();
  await vos.check('Durchsicht geändert');

  const del = page.getByRole('button', { name: t('action.delete'), exact: true });
  await del.scrollIntoViewIfNeeded();
  expect(await overlaps(del, nav)).toBe(false);
  await del.click();
  const dialog = page.getByRole('dialog', { name: t('inspection.deleteTitle') });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('action.cancel'), exact: true })).toBeFocused();
  await vos.check('Löschdialog');
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(del).toBeFocused();
  await del.click();
  await expect(dialog).toBeVisible();
  await dialog.getByRole('button', { name: t('action.delete'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await expect(page.getByText(t('inspection.empty'))).toBeVisible();
  await vos.check('Volk ohne Durchsicht');
  await expectActive(page, 'nav.hives');

  // Through the menu, without loading the page again: the mark on window stays.
  await page.evaluate(() => ((window as { vosMark?: boolean }).vosMark = true));
  await openMenuEntry(page, 'nav.hives');
  await expect(page).toHaveURL(/\/hives$/);
  await expect(page.getByRole('heading', { level: 1, name: t('hive.allTitle') })).toBeVisible();
  await expect(page.getByRole('main').getByRole('link', { name: n.hive, exact: true })).toBeVisible();
  await expectActive(page, 'nav.hives');
  await vos.check('Völker über das Menü');

  await openMenuEntry(page, 'nav.inventory');
  await expect(page.getByRole('heading', { level: 1, name: t('inventory.title') })).toBeVisible();
  await expectActive(page, 'nav.inventory');
  await vos.check('Lager über das Menü');

  await moreButton(page).click();
  const more = page.getByRole('dialog', { name: topbarText('navMore') });
  await expect(more.getByRole('link')).toHaveText(UNDER_MORE.map((k) => t(k)));
  await vos.check('Menü „Mehr“');
  await more.getByRole('link', { name: t('nav.feedTypes'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('feedTypes.title') })).toBeVisible();
  await expectActive(page, 'nav.feedTypes');

  await openMenuEntry(page, 'nav.apiaries');
  await expect(page.getByRole('heading', { level: 1, name: t('apiary.listTitle') })).toBeVisible();
  await expect(page.getByRole('main').getByRole('link', { name: n.apiary, exact: true })).toBeVisible();
  // Futtersorten only through the menu: the head of /apiaries has no link there.
  await expect(page.getByRole('main').getByRole('link', { name: t('nav.feedTypes'), exact: true })).toHaveCount(0);
  await expect(page.getByRole('main').locator('a[href$="/feed-types"]')).toHaveCount(0);
  await expectActive(page, 'nav.apiaries');
  expect(await page.evaluate(() => (window as { vosMark?: boolean }).vosMark)).toBe(true);
  await vos.check('Stände über das Menü');
});
